package desktop

import (
	"crypto/rand"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// OpenCURLDraft parses data only; it never executes the command or writes a
// request/environment file. Credentials retain the existing import scrubbing.
func (a *App) OpenCURLDraft() {
	if a == nil || a.ps == nil {
		return
	}
	st := a.Interop()
	secrets := map[string]string{}
	parsed, err := core.ParseCURLCommand(strings.TrimSpace(st.CURLInput), core.ImportOptions{CaptureSecret: func(name, value string) { secrets[name] = value }})
	if err != nil {
		st.ImportErr = err.Error()
		return
	}
	if parsed.Blocked || parsed.Request == nil {
		st.ImportErr = a.interopMsg().CURLDraftBlocked
		return
	}
	req := parsed.Request
	req.ID = "curl-draft-" + rand.Text()
	if name := strings.TrimSpace(st.ImportRequestName); name != "" {
		req.Name = name
	}
	a.ps.openRequest(&core.RequestEntry{Request: req})
	tab := a.ps.activeTab()
	tab.Unsaved = true
	tab.ImportedSecrets = secrets
	tab.ImportNotes = parsed.Losses
	tab.DraftFolder = strings.TrimSpace(st.ImportTargetFolder)
	tab.Dirty = true
	a.ps.sel = ""
	st.ImportOpen = false
	st.CURLInput = ""
	st.StagedPlan = nil
	st.ImportErr = ""
	a.status = a.interopMsg().CURLDraftOpened
}

func (a *App) curlDraftImportModal(c *ui.Context, t *ui.Theme, st *InteropState) {
	im := a.interopMsg()
	uikit.Modal(c, &st.ImportOpen, func() {
		uikit.DialogContentAuto(c, 720, 420).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				uikit.DialogTitle(c, im.ImportCURLMenuLabel).Grow(1)
				if uikit.Button(c, im.CloseButton).Label("tool-dialog-close").Clicked() {
					st.ImportOpen = false
				}
			})
			ui.Scroll(c).FillWidth().MinHeight(0).Label("tool-dialog-scroll").Children(func() {
				ui.Column(c).FillWidth().Gap(uikit.GapFields).Children(func() {
					labels := []string{im.SourceCURL, im.SourcePostman, im.SourcePortableBundle}
					if _, changed := uikit.FormSegmented(c, uikit.PaletteFor(t), &st.ImportSourceKind, labels); changed {
						st.StagedPlan = nil
						st.ImportErr = ""
						st.ConflictPolicyIdx = defaultConflictPolicyIdx(st.ImportSourceKind)
					}
					ui.Text(c, im.CURLDraftHint).TextColor(t.TextMuted)
					ui.Text(c, im.CURLInputLabel).TextColor(t.TextMuted)
					uikit.TextArea(c, &st.CURLInput).FillWidth().Height(150).Font(a.codeFont()).FontSize(12).
						Label("curl-draft-input").Placeholder(im.CURLPlaceholder)
					if st.ImportErr != "" {
						ui.Text(c, a.displayImportError(st.ImportErr)).TextColor(t.Danger)
					}
				})
			})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if uikit.Button(c, im.CloseButton).Clicked() {
					st.ImportOpen = false
				}
				if uikit.PrimaryButton(c, im.CURLDraftOpen).Clicked() {
					a.OpenCURLDraft()
				}
			})
		})
	})
}

// persistDraft promotes the existing tab, preserving its response and editor.
func (ps *projectState) persistDraft(tab *Tab, folder, name string) error {
	req, err := requestFromTab(tab)
	if err != nil {
		return err
	}
	entry, err := ps.project.SaveRequestAs(req, collectionRelOf(folder), name)
	if err != nil {
		return err
	}
	tab.Entry = entry
	tab.Title = entry.Request.Name
	tab.Baseline = entry.BaselineDigest
	tab.Unsaved = false
	tab.DraftFolder = ""
	tab.Dirty = false
	if tab.bodyState != nil {
		tab.bodyState.loadedReq = entry.Request
	}
	ps.expandChain(filepath.ToSlash(filepath.Dir(entry.RelPath)))
	ps.sel = "req:" + entry.Request.ID
	return nil
}

// tabSecretProvider keeps imported credentials scoped to one tab, even when
// separate imports use the same slot name. The session file is local/private.
type tabSecretProvider struct {
	local    map[string]string
	fallback core.SecretProvider
}

func (s tabSecretProvider) Get(name string) (string, bool) {
	if value, ok := s.local[name]; ok {
		return value, true
	}
	if s.fallback != nil {
		return s.fallback.Get(name)
	}
	return "", false
}
func (a *App) secretsForTab(tab *Tab) core.SecretProvider {
	if tab == nil || len(tab.ImportedSecrets) == 0 {
		return a.mgrSecrets()
	}
	return tabSecretProvider{local: tab.ImportedSecrets, fallback: a.mgrSecrets()}
}
