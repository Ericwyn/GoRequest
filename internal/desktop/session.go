package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Ericwyn/goto/internal/core"
)

// This file keeps a project's open tabs, and the unsaved edits in them, across
// closing and reopening the project. The session lives next to config.json
// (never inside the project or Git), one file per project, readable only by
// the user because a draft may hold inline credentials.
//
// With the preference on (the default), closing a window or quitting keeps
// request and document drafts in the session instead of asking to save or
// discard them. Edits that cannot be written into a session (an environment
// or suite editor draft, or a request draft the request model cannot encode)
// still go through the close guard. Closing a single tab is unchanged: a dirty
// tab still asks to save, discard or cancel.

const sessionFormatVersion = 1

type sessionTab struct {
	ImportedSecrets map[string]string `json:"importedSecrets,omitempty"`
	ImportNotes     []core.LossItem   `json:"importNotes,omitempty"`
	Unsaved         bool              `json:"unsaved,omitempty"`
	DraftFolder     string            `json:"draftFolder,omitempty"`
	Kind            string            `json:"kind"`
	RequestID       string            `json:"requestId,omitempty"`
	DocRel          string            `json:"docRel,omitempty"`
	// Draft is the unsaved content: request YAML or document text. Empty for
	// a tab without unsaved edits.
	Draft    string `json:"draft,omitempty"`
	Baseline string `json:"baseline,omitempty"`
}

type sessionFile struct {
	Version int          `json:"version"`
	Root    string       `json:"root"`
	Active  int          `json:"active"`
	Tabs    []sessionTab `json:"tabs"`
}

// sessionInterval throttles the background session write.
const sessionInterval = 5 * time.Second

func (a *App) restoreTabsOn() bool {
	return a != nil && a.mgr != nil && a.mgr.cfg != nil && a.mgr.cfg.restoreTabsEnabled()
}

// sessionPath is the session file of this window's project, or "" when the
// app has no config directory (tests with an in-memory config, for example).
func (a *App) sessionPath() string {
	if a == nil || a.mgr == nil || a.mgr.cfg == nil || a.mgr.cfg.path == "" || a.ps == nil {
		return ""
	}
	return filepath.Join(filepath.Dir(a.mgr.cfg.path), "sessions", historyKey(a.ps)+".json")
}

// tabSessionDraft returns the unsaved content of tab for the session and
// whether it can be kept there. A clean tab keeps nothing and is always fine.
func tabSessionDraft(ps *projectState, tab *Tab) (string, bool) {
	if tab == nil || ps == nil || ps.project == nil {
		return "", false
	}
	switch tab.Kind {
	case "request":
		if tab.Entry == nil || tab.Entry.Request == nil {
			return "", false
		}
		// Pick up text typed into the legacy body editor on an earlier frame,
		// as saving does.
		if tab.bodyEditor != nil && tab.bodyBuiltIdx == tab.BodyIdx {
			if s := tab.bodyEditor.Buffer.String(); s != tab.BodyText {
				tab.BodyText = s
				tab.Dirty = true
			}
		}
		if !tab.Dirty {
			return "", true
		}
		req, err := requestForSaveFromTab(ps, tab)
		if err != nil || req == nil {
			return "", false
		}
		data, err := ps.project.EncodeRequest(req)
		if err != nil {
			return "", false
		}
		return string(data), true
	case "doc":
		if tab.flushDocEdit != nil {
			tab.flushDocEdit()
		}
		if !tab.Dirty {
			return "", true
		}
		return string(documentBytesForSave(tab)), true
	}
	return "", false
}

// tabNeedsCloseGuard reports whether closing the window must ask about tab:
// it has unsaved edits that the session will not keep.
func (a *App) tabNeedsCloseGuard(tab *Tab) bool {
	if tab == nil || !tab.Dirty {
		return false
	}
	if !a.restoreTabsOn() || a.sessionPath() == "" {
		return true
	}
	_, ok := tabSessionDraft(a.ps, tab)
	return !ok
}

// needsCloseGuard replaces hasDirty for closing the window or quitting.
func (a *App) needsCloseGuard() bool {
	if a == nil || a.ps == nil {
		return false
	}
	ps := a.ps
	if (ps.envUI != nil && ps.envUI.open && ps.envUI.dirty()) || (ps.suiteUI != nil && ps.suiteUI.dirty()) {
		return true
	}
	for _, tab := range ps.tabs {
		if a.tabNeedsCloseGuard(tab) {
			return true
		}
	}
	return false
}

// discardForClose is the close guard's Discard. With sessions on it drops only
// what the session cannot keep, so drafts it holds survive the close.
func (a *App) discardForClose() {
	if !a.restoreTabsOn() || a.sessionPath() == "" {
		a.clearDirty()
		return
	}
	if s := a.suiteEditorState(false); s != nil {
		s.reset()
	}
	if a.ps.envUI != nil {
		a.ps.envUI.close()
	}
	for _, tab := range a.ps.tabs {
		if !a.tabNeedsCloseGuard(tab) {
			continue
		}
		if tab.Kind == "request" {
			a.ps.reloadRequestTab(tab)
		} else {
			tab.Dirty = false
		}
	}
}

func (a *App) buildSession() sessionFile {
	sf := sessionFile{Version: sessionFormatVersion, Root: a.ps.root, Active: a.ps.active}
	for i, tab := range a.ps.tabs {
		draft, ok := tabSessionDraft(a.ps, tab)
		st := sessionTab{Kind: tab.Kind, Baseline: tab.Baseline, Unsaved: tab.Unsaved, DraftFolder: tab.DraftFolder, ImportedSecrets: tab.ImportedSecrets, ImportNotes: tab.ImportNotes}
		switch tab.Kind {
		case "request":
			if tab.Entry == nil || tab.Entry.Request == nil {
				continue
			}
			st.RequestID = tab.Entry.Request.ID
		case "doc":
			st.DocRel = tab.DocRel
		default:
			continue
		}
		if ok {
			st.Draft = draft
		}
		if i == a.ps.active {
			sf.Active = len(sf.Tabs)
		}
		sf.Tabs = append(sf.Tabs, st)
	}
	if sf.Active >= len(sf.Tabs) {
		sf.Active = len(sf.Tabs) - 1
	}
	if sf.Active < 0 {
		sf.Active = 0
	}
	return sf
}

// saveSession writes this project's session, or removes it when there is
// nothing to restore or the preference is off. Failures are reported on the
// status line; they never block closing the window.
func (a *App) saveSession() {
	path := a.sessionPath()
	if path == "" || a.ps == nil {
		return
	}
	if !a.restoreTabsOn() {
		_ = os.Remove(path)
		a.sessionLast = nil
		return
	}
	flushAppDocEdits(a)
	sf := a.buildSession()
	if len(sf.Tabs) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			a.status = translate(a.msg().SessionSaveFailed, err.Error())
		}
		a.sessionLast = nil
		return
	}
	data, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return
	}
	if string(data) == string(a.sessionLast) {
		return
	}
	if err := writePrivateFileAtomic(path, data); err != nil {
		a.status = translate(a.msg().SessionSaveFailed, err.Error())
		return
	}
	a.sessionLast = data
}

// sessionTick is the background session write, throttled to sessionInterval,
// so a crash or forced kill loses at most a few seconds of drafts.
func (a *App) sessionTick(now time.Time) {
	if a == nil || a.closed {
		return
	}
	if !a.sessionLastAt.IsZero() && now.Sub(a.sessionLastAt) < sessionInterval {
		return
	}
	a.sessionLastAt = now
	a.saveSession()
}

// restoreSession reopens the tabs recorded for this project and reapplies
// their drafts. A tab whose request or document no longer exists is skipped.
// A draft keeps its old baseline, so saving it over a file that changed on
// disk meanwhile goes through the normal conflict flow.
func (a *App) restoreSession() (restored, drafts, missing int) {
	path := a.sessionPath()
	if path == "" || !a.restoreTabsOn() {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var sf sessionFile
	if json.Unmarshal(data, &sf) != nil || sf.Version != sessionFormatVersion {
		return
	}
	ps := a.ps
	active := -1
	for i, st := range sf.Tabs {
		var tab *Tab
		switch st.Kind {
		case "request":
			if st.Unsaved {
				req, err := core.DecodeRequestYAML([]byte(st.Draft))
				if err != nil {
					missing++
					continue
				}
				ps.openRequest(&core.RequestEntry{Request: req, CollectionVars: ps.draftCollectionVars(st.DraftFolder)})
				tab = ps.activeTab()
				tab.Unsaved, tab.Dirty, tab.DraftFolder = true, true, st.DraftFolder
				drafts++
				break
			}
			entry := ps.project.Requests[st.RequestID]
			if entry == nil || entry.Request == nil {
				missing++
				continue
			}
			ps.openRequest(entry)
			tab = ps.activeTab()
			if st.Draft != "" {
				if applyRequestDraft(ps, tab, st) {
					drafts++
				}
			}
		case "doc":
			if err := ps.openDoc(st.DocRel); err != nil {
				missing++
				continue
			}
			tab = ps.activeTab()
			if st.Draft != "" && tab.DocEditor != nil && tab.DocEditor.Buffer != nil {
				tab.DocEditor.Buffer.Set(st.Draft)
				tab.Baseline = st.Baseline
				tab.Dirty = tab.DocEditor.Buffer.Modified()
				if tab.Dirty {
					drafts++
				}
			}
		default:
			continue
		}
		if tab != nil {
			tab.ImportedSecrets = st.ImportedSecrets
			tab.ImportNotes = st.ImportNotes
		}
		restored++
		if i == sf.Active {
			active = len(ps.tabs) - 1
		}
	}
	if active >= 0 && active < len(ps.tabs) {
		ps.active = active
	}
	a.sessionLast = data
	return
}

// applyRequestDraft loads an unsaved request draft into tab while keeping the
// tab bound to the stored request, so Save writes the draft and Discard goes
// back to the file on disk.
func applyRequestDraft(ps *projectState, tab *Tab, st sessionTab) bool {
	if tab == nil || tab.Entry == nil {
		return false
	}
	req, err := core.DecodeRequestYAML([]byte(st.Draft))
	if err != nil || req.ID != tab.Entry.Request.ID {
		return false
	}
	entry := tab.Entry
	draft := *entry
	draft.Request = req
	fillTabFromRequest(tab, &draft, ps.project)
	tab.Entry = entry
	// The body editor state is built from the draft but keyed to the stored
	// request, so it is not reset back to the file's body on the next frame.
	bs := newBodyStateFromRequest(req, ps, nil)
	bs.loadedReq = entry.Request
	tab.bodyState = bs
	tab.Dirty = true
	bs.syncLegacyFields(tab)
	bs.wasTabDirty = true
	if st.Baseline != "" {
		tab.Baseline = st.Baseline
	}
	return true
}

// writePrivateFileAtomic writes data to path through a temporary file and a
// rename, readable and writable by the user only.
func writePrivateFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".session-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// saveAllSessions writes every open project's session before a quit.
func (m *Manager) saveAllSessions() {
	if m == nil {
		return
	}
	for _, app := range m.workspaces {
		if app != nil && !app.closed {
			app.saveSession()
		}
	}
}
