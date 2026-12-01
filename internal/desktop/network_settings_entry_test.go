package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The request editor no longer carries a timeout badge or a Settings tab:
// network, proxy, TLS and timeout options are project-level and open from the
// project menu's Network & TLS dialog.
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

func TestProjectMenuOpensNetworkSettingsForActiveRequest(t *testing.T) {
	a, ps := openTestProject(t, "NetworkFromMenu")
	tab := openRequestTabs(t, ps, "Req")[0]
	tab.Timeout = "3s"
	st := projectNetStateFor(ps, a)
	nm := a.networkMsg()

	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if err := tt.Click(ps.name()); err != nil {
		t.Fatalf("open project menu: %v", err)
	}
	if err := tt.Click(nm.NetworkBtn); err != nil {
		t.Fatalf("choose Network & TLS: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !st.netModalOpen || !tt.HasText(nm.NetworkModalTitle) {
		t.Fatalf("network dialog did not open; texts=%v", tt.Texts())
	}
	// The dialog edits the active request's overall timeout.
	if !tt.HasText(nm.RequestTimeoutHeader) || tt.HasText(nm.TimeoutNoTabHint) {
		t.Fatalf("dialog lost the active request's timeout card; texts=%v", tt.Texts())
	}
	if err := tt.Click(a.msg().Close); err != nil {
		t.Fatal(err)
	}
	if st.netModalOpen {
		t.Fatal("Close did not dismiss the dialog")
	}
}

// With no request active (a document tab, or none), the project-level dialog
// still opens and explains where the per-request timeout is set.
func TestNetworkSettingsOpensWithoutActiveRequest(t *testing.T) {
	a, ps := openTestProject(t, "NetworkNoRequest")
	ps.active = -1
	st := projectNetStateFor(ps, a)
	a.openNetworkSettingsModal(ps)
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if !st.netModalOpen || !tt.HasText(a.networkMsg().TimeoutNoTabHint) {
		t.Fatalf("dialog missing without a request tab; texts=%v", tt.Texts())
	}
}
