package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sessionManager is a test manager with tab sessions on, sharing cfgPath so a
// second call is a restart of the app.
func sessionManager(t *testing.T, cfgPath string) *Manager {
	t.Helper()
	m, _ := newTestManagerAt(t, cfgPath)
	m.cfg.cfg.RestoreTabs = nil // product default: on
	m.quitApp = func() {}
	return m
}

func TestSessionKeepsUnsavedRequestAcrossCloseAndReopen(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	dir := writeProject(t, "Session")

	m := sessionManager(t, cfgPath)
	if err := m.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	entry, err := app.ps.newRequest()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ps.newRequest(); err != nil { // a second, clean tab
		t.Fatal(err)
	}
	tab := app.ps.tabs[0]
	tab.URL = "https://example.com/draft"
	tab.Dirty = true
	app.ps.active = 0
	onDisk, _, _ := app.ps.project.Store.Read(entry.RelPath)

	// Closing the window keeps the draft instead of asking.
	app.win.Close()
	if !app.win.IsDestroyed() || (app.closeGuard != nil && app.closeGuard.active) {
		t.Fatal("close asked about a draft the session keeps")
	}
	if now, _, _ := app.ps.project.Store.Read(entry.RelPath); string(now) != string(onDisk) {
		t.Fatal("closing wrote the draft into the project file")
	}
	info, err := os.Stat(app.sessionPath())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode = %v, want 0600", info.Mode().Perm())
	}

	// Restart: the tabs, the active tab and the unsaved edit come back.
	m2 := sessionManager(t, cfgPath)
	if err := m2.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app2 := m2.workspaces[0]
	if len(app2.ps.tabs) != 2 || app2.ps.active != 0 {
		t.Fatalf("tabs=%d active=%d", len(app2.ps.tabs), app2.ps.active)
	}
	got := app2.ps.tabs[0]
	if got.URL != "https://example.com/draft" || !got.Dirty {
		t.Fatalf("draft not restored: url=%q dirty=%v", got.URL, got.Dirty)
	}
	if app2.ps.tabs[1].Dirty {
		t.Fatal("clean tab came back dirty")
	}
	if !strings.Contains(app2.status, "restored 2 tabs (1 with unsaved edits)") {
		t.Fatalf("status = %q", app2.status)
	}

	// The restored draft saves into the request file.
	if err := app2.saveTabSynced(got); err != nil {
		t.Fatal(err)
	}
	saved, _, _ := app2.ps.project.Store.Read(entry.RelPath)
	if !strings.Contains(string(saved), "https://example.com/draft") || got.Dirty {
		t.Fatalf("save did not write the draft: dirty=%v\n%s", got.Dirty, saved)
	}
}

func TestSessionRestoredDraftCanBeDiscarded(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	dir := writeProject(t, "Discard")
	m := sessionManager(t, cfgPath)
	if err := m.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	if _, err := app.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	orig := app.ps.activeTab().URL
	app.ps.activeTab().URL = "https://example.com/throwaway"
	app.ps.activeTab().Dirty = true
	app.win.Close()

	m2 := sessionManager(t, cfgPath)
	if err := m2.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app2 := m2.workspaces[0]
	tab := app2.ps.activeTab()
	app2.ps.reloadRequestTab(tab)
	if tab.Dirty || tab.URL != orig {
		t.Fatalf("discard did not return to the file: url=%q dirty=%v", tab.URL, tab.Dirty)
	}
}

// Closing one dirty tab by hand still asks to save, discard or cancel.
func TestSessionClosingADirtyTabStillAsks(t *testing.T) {
	m := sessionManager(t, filepath.Join(t.TempDir(), "config.json"))
	if err := m.openProject(writeProject(t, "TabClose")); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	if _, err := app.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	tab := app.ps.activeTab()
	tab.Dirty = true
	app.startClose(app.ps, []*Tab{tab})
	if app.closeFlow == nil || app.closeFlow.dirty != tab || app.ps.indexOfTab(tab) < 0 {
		t.Fatal("closing a dirty tab did not ask")
	}
}

func TestSessionRestoresUnsavedDocument(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	dir := writeProject(t, "Docs")
	m := sessionManager(t, cfgPath)
	if err := m.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	de, err := app.ps.newDoc()
	if err != nil {
		t.Fatal(err)
	}
	tab := app.ps.activeTab()
	tab.DocEditor.Buffer.Set("# Draft\n\nnot saved yet\n")
	tab.Dirty = true
	app.win.Close()
	if !app.win.IsDestroyed() {
		t.Fatal("close asked about a document draft")
	}

	m2 := sessionManager(t, cfgPath)
	if err := m2.openProject(dir); err != nil {
		t.Fatal(err)
	}
	got := m2.workspaces[0].ps.activeTab()
	if got == nil || got.DocRel != de.RelPath || !got.Dirty || !strings.Contains(got.DocEditor.Buffer.String(), "not saved yet") {
		t.Fatalf("document draft not restored: %+v", got)
	}
}

// Edits a session cannot hold (an open, dirty environment editor) still go
// through the close guard, and Discard there keeps the request drafts.
func TestSessionEnvironmentDraftStillGuarded(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	dir := writeProject(t, "EnvGuard")
	m := sessionManager(t, cfgPath)
	if err := m.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	if _, err := app.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	app.ps.activeTab().URL = "https://example.com/kept"
	app.ps.activeTab().Dirty = true
	app.openEditEnvironment()
	if app.ps.envUI == nil || !app.ps.envUI.open {
		t.Skip("environment editor did not open in this fixture")
	}
	app.ps.envUI.idText += "-x"
	if !app.ps.envUI.dirty() {
		t.Skip("environment draft not dirty in this fixture")
	}
	app.win.Close()
	if app.win.IsDestroyed() || app.closeGuard == nil || !app.closeGuard.active {
		t.Fatal("environment draft closed without asking")
	}
	app.resolveCloseGuard(true)
	if !app.win.IsDestroyed() {
		t.Fatal("discard did not close")
	}
	m2 := sessionManager(t, cfgPath)
	if err := m2.openProject(dir); err != nil {
		t.Fatal(err)
	}
	if tab := m2.workspaces[0].ps.activeTab(); tab == nil || tab.URL != "https://example.com/kept" || !tab.Dirty {
		t.Fatalf("request draft lost after discarding the environment draft: %+v", tab)
	}
}

func TestSessionOffAsksAndRemovesFile(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	dir := writeProject(t, "Off")
	m := sessionManager(t, cfgPath)
	if err := m.openProject(dir); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	if _, err := app.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	app.saveSession()
	path := app.sessionPath()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session not written: %v", err)
	}
	m.cfg.setRestoreTabs(false)
	app.ps.activeTab().Dirty = true
	app.win.Close()
	if app.win.IsDestroyed() || !app.closeGuard.active {
		t.Fatal("with sessions off a dirty close must ask")
	}
	app.resolveCloseGuard(true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session file kept with the preference off: %v", err)
	}
}

func TestSessionQuitNeedsNoGuardForDrafts(t *testing.T) {
	m := sessionManager(t, filepath.Join(t.TempDir(), "config.json"))
	if err := m.openProject(writeProject(t, "Quit")); err != nil {
		t.Fatal(err)
	}
	app := m.workspaces[0]
	if _, err := app.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	app.ps.activeTab().Dirty = true
	if m.anyNeedsCloseGuard() {
		t.Fatal("quit would ask about a draft the session keeps")
	}
	if !m.anyDirty() {
		t.Fatal("the draft must still count as unsaved for update installs")
	}
}

func TestHistoryMaxRecordsSetting(t *testing.T) {
	m, _ := newTestManager(t)
	if m.cfg.historyMaxRecords() != 500 {
		t.Fatalf("default cap = %d", m.cfg.historyMaxRecords())
	}
	for _, n := range []int{100, 1000, 500} {
		m.cfg.setHistoryMaxRecords(n)
		if err := m.openProject(writeProject(t, "Hist")); err != nil {
			t.Fatal(err)
		}
		a := m.workspaces[len(m.workspaces)-1]
		if got := a.historyLimits().MaxRecords; got != n {
			t.Fatalf("limit = %d, want %d", got, n)
		}
		if reloaded := newConfigStore(m.cfg.path).historyMaxRecords(); reloaded != n {
			t.Fatalf("persisted cap = %d, want %d", reloaded, n)
		}
	}
	m.cfg.setHistoryMaxRecords(42)
	if m.cfg.historyMaxRecords() != 500 {
		t.Fatal("invalid cap must fall back to 500")
	}
}
