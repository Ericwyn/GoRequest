package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

// Drive the actual recent-project row. Calling Manager.openProject directly
// would bypass the Sidebar.Changed route that caused the original regression.
func TestWelcomeRecentReopensAfterProjectClose(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, zoom := range []float32{1, 2} {
			t.Run(fmt.Sprintf("%s/%gx", lang, zoom), func(t *testing.T) {
				m, factory := newTestManager(t)
				m.cfg.cfg.Language = string(lang)
				m.cfg.cfg.InterfaceScale = zoom
				dir := writeProject(t, "Example service")
				root := mustRoot(t, dir)
				m.cfg.addRecent(root, "Example service")
				m.showWelcome("")
				chooser := m.welcome
				tt := ui.NewTester(chooser.view, 900, 800)
				label := m.recentLabelWithPin(m.cfg.recent()[0])
				var previous *App
				for cycle := 0; cycle < 3; cycle++ {
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					if len(m.workspaces) != 1 {
						t.Fatalf("cycle %d: recent row did not open project (workspaces=%d selection=%q)", cycle, len(m.workspaces), chooser.sel)
					}
					a := m.workspaces[0]
					if a == previous || !a.win.IsVisible() || chooser.win.IsVisible() {
						t.Fatalf("cycle %d: wrong project/chooser lifecycle", cycle)
					}
					a.win.Close()
					tt.Frame()
					if !a.closed || !a.win.IsDestroyed() || len(m.workspaces) != 0 || m.welcome != chooser || !chooser.win.IsVisible() {
						t.Fatalf("cycle %d: close did not return to original chooser", cycle)
					}
					previous = a
				}
				if got := len(factory.created); got != 4 { // one chooser, three project windows
					t.Fatalf("created %d windows, want 4", got)
				}
			})
		}
	}
}

func TestWelcomeRecentKeyboardCanReopenSameProject(t *testing.T) {
	m, _ := newTestManager(t)
	dir := writeProject(t, "Keyboard service")
	m.cfg.addRecent(mustRoot(t, dir), "Keyboard service")
	m.showWelcome("")
	tt := ui.NewTester(m.welcome.view, 900, 800)
	label := m.recentLabelWithPin(m.cfg.recent()[0])
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 2; cycle++ {
		m.workspaces[0].win.Close()
		tt.Frame()
		// The sidebar retains focus but must not retain the consumed choice.
		tt.Key(0, ui.KeyDown)
		if len(m.workspaces) != 1 || !m.workspaces[0].win.IsVisible() {
			t.Fatalf("cycle %d: keyboard could not reopen the same recent", cycle)
		}
	}
}

func TestWelcomeRecentCanRefocusAfterCancelledClose(t *testing.T) {
	m, factory := newTestManager(t)
	dir := writeProject(t, "Dirty service")
	root := mustRoot(t, dir)
	m.cfg.addRecent(root, "Dirty service")
	m.showWelcome("")
	chooser := m.welcome
	tt := ui.NewTester(chooser.view, 900, 800)
	label := m.recentLabelWithPin(m.cfg.recent()[0])
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	a := m.workspaces[0]
	if _, err := a.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	a.ps.activeTab().BodyText = "keep this unsaved body"
	a.ps.activeTab().Dirty = true
	a.win.Close()
	if a.win.IsDestroyed() || a.closeGuard == nil || !a.closeGuard.active {
		t.Fatal("dirty close was not guarded")
	}
	a.cancelCloseGuard()
	// Switching back to the chooser while the project is still alive must
	// also let the same recent row activate it without creating a duplicate.
	a.win.Hide()
	m.showWelcome("")
	tt.Frame()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(m.workspaces) != 1 || m.workspaces[0] != a || !a.win.IsVisible() || len(factory.created) != 2 {
		t.Fatal("recent row did not refocus the existing project")
	}
	if tab := a.ps.activeTab(); !tab.Dirty || tab.BodyText != "keep this unsaved body" {
		t.Fatal("refocus lost unsaved edits")
	}
	a.win.Close()
	a.resolveCloseGuard(true)
	tt.Frame()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(m.workspaces) != 1 || m.workspaces[0] == a || !m.workspaces[0].win.IsVisible() {
		t.Fatal("recent row did not reopen after discarding and closing")
	}
}

func TestWelcomeRecentRetriesAfterOpenFailure(t *testing.T) {
	m, _ := newTestManager(t)
	dir := filepath.Join(t.TempDir(), "temporarily-missing")
	m.cfg.addRecent(dir, "Recoverable service")
	m.showWelcome("")
	chooser := m.welcome
	tt := ui.NewTester(chooser.view, 900, 800)
	label := m.recentLabelWithPin(m.cfg.recent()[0])
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(m.workspaces) != 0 || chooser.sel != "" || chooser.status == "" || !chooser.win.IsVisible() {
		t.Fatal("failed open must leave the chooser retryable with feedback")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := core.NewProject(dir, "Recoverable service"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(m.workspaces) != 1 || m.workspaces[0].ps.root != mustRoot(t, dir) {
		t.Fatal("same recent row could not retry after the project became available")
	}
}
