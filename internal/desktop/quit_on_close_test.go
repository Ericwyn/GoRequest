package desktop

import (
	"testing"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/egoist/mygo/ui"
)

func TestQuitOnProjectCloseSettingWritesConfig(t *testing.T) {
	m, _ := newTestManager(t)
	cfg, prefs := m.cfg, m.workspacePrefs()
	msgs := messagesFor(cfg.language())
	if cfg.quitOnProjectCloseEnabled() {
		t.Fatal("quit-on-close must default to off")
	}
	tt := ui.NewTester(func(c *ui.Context) {
		p := uikit.PaletteFor(c.Theme())
		ui.Column(c).Width(420).Children(func() {
			settingsCategoryContent(c, p, msgs, settingsCategoryStartup, cfg, prefs, func(string) {})
		})
	}, 420, 400)
	if !tt.HasText(msgs.StartupLabel) || msgs.StartupLabel != "Startup & Close" {
		t.Fatalf("group title = %q", msgs.StartupLabel)
	}
	if err := tt.Click(msgs.QuitOnProjectClose); err != nil {
		t.Fatal(err)
	}
	if !cfg.quitOnProjectCloseEnabled() {
		t.Fatal("click did not enable quit-on-close")
	}
	if !newConfigStore(cfg.path).quitOnProjectCloseEnabled() {
		t.Fatal("setting not persisted")
	}
}

func TestClosingLastProjectQuitsWhenEnabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		m, _ := newTestManager(t)
		quits := 0
		m.quitApp = func() { quits++ }
		m.cfg.setQuitOnProjectClose(enabled)
		root := writeProject(t, "QuitOnClose")
		if err := m.openProject(root); err != nil {
			t.Fatal(err)
		}
		m.workspaces[0].win.Close()
		if len(m.workspaces) != 0 {
			t.Fatalf("workspace not closed: %d", len(m.workspaces))
		}
		welcome := m.welcome != nil && m.welcome.win != nil && m.welcome.win.IsVisible()
		if enabled {
			if quits != 1 || welcome {
				t.Fatalf("enabled: quits=%d welcome=%v", quits, welcome)
			}
			if m.cfg.lastProject() == "" {
				t.Fatal("quit should keep the last project for the next launch")
			}
		} else if quits != 0 || !welcome {
			t.Fatalf("disabled: quits=%d welcome=%v", quits, welcome)
		}
	}
}

// With two projects open, closing one keeps the app running either way.
func TestClosingOneOfTwoProjectsDoesNotQuit(t *testing.T) {
	m, _ := newTestManager(t)
	quits := 0
	m.quitApp = func() { quits++ }
	m.cfg.setQuitOnProjectClose(true)
	for _, n := range []string{"A", "B"} {
		if err := m.openProject(writeProject(t, n)); err != nil {
			t.Fatal(err)
		}
	}
	m.workspaces[0].win.Close()
	if quits != 0 || len(m.workspaces) != 1 {
		t.Fatalf("quits=%d workspaces=%d", quits, len(m.workspaces))
	}
}
