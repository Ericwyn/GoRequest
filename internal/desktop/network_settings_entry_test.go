package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The request editor no longer carries a timeout badge or a Settings tab:
// network, proxy, TLS and timeout options live in Settings > Network & TLS.
func TestRequestEditorHasNoTimeoutBadgeOrSettingsTab(t *testing.T) {
	a, ps := openTestProject(t, "NoTimeoutBadge")
	tab := openRequestTabs(t, ps, "Req")[0]
	tab.URL = "https://example.com/api"
	// Hide the rail so its Settings (gear) button does not match below.
	a.sidebarHidden = true
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	for _, gone := range []string{"Timeout 10s", "Settings"} {
		if tt.HasText(gone) {
			t.Fatalf("%q still rendered in the request editor; texts=%v", gone, tt.Texts())
		}
	}
	for _, kept := range []string{a.msg().ParamsTab, a.msg().TestsTab} {
		if !tt.HasText(kept) {
			t.Fatalf("request tab %q missing; texts=%v", kept, tt.Texts())
		}
	}
}

// Settings has a Network & TLS category that edits the active request's
// overall timeout and the device network settings.
func TestSettingsNetworkCategoryForActiveRequest(t *testing.T) {
	a, ps := openTestProject(t, "NetworkInSettings")
	tab := openRequestTabs(t, ps, "Req")[0]
	tab.Timeout = "3s"
	nm := a.networkMsg()

	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if err := tt.Click(a.msg().Settings); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if err := tt.Click(settingsCategoryTitles(langEnglish)[settingsCategoryNetwork]); err != nil {
		t.Fatalf("choose Network & TLS: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("network-settings-pane") || !tt.HasText(nm.RequestTimeoutHeader) || tt.HasText(nm.TimeoutNoTabHint) {
		t.Fatalf("network category missing the active request's timeout card; texts=%v", tt.Texts())
	}
	if _, ok := tt.Find(nm.SaveNetworkSettingsBtn); !ok {
		t.Fatal("save button missing")
	}
	// The project menu no longer carries a separate entry.
	a.showSettings = false
	tt.Frame()
	if err := tt.Click(ps.name()); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(nm.NetworkBtn) {
		t.Fatal("project menu still has a Network & TLS entry")
	}
}

// The response Network view's shortcut opens Settings at Network & TLS.
func TestOpenNetworkSettingsJumpsToCategory(t *testing.T) {
	a, ps := openTestProject(t, "NetworkJump")
	ps.active = -1
	a.openNetworkSettingsModal(ps)
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if !a.showSettings || !tt.HasText("network-settings-pane") || !tt.HasText(a.networkMsg().TimeoutNoTabHint) {
		t.Fatalf("settings did not open at Network & TLS; texts=%v", tt.Texts())
	}
	if a.settingsJump != 0 {
		t.Fatalf("jump not consumed: %d", a.settingsJump)
	}
}

// The project chooser has no project, so its Network & TLS category explains
// where the settings become available instead of drawing an empty form.
func TestWelcomeSettingsNetworkCategoryNeedsProject(t *testing.T) {
	m, _ := newTestManager(t)
	m.showWelcome("")
	m.welcome.showSettings = true
	tt := ui.NewTester(m.welcome.view, 720, 640)
	tt.Frame()
	if err := tt.Click(settingsCategoryTitles(langEnglish)[settingsCategoryNetwork]); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(m.msg().NetworkNeedsProject) {
		t.Fatalf("missing hint; texts=%v", tt.Texts())
	}
}
