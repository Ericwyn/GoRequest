package desktop

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHeaderActionHeightsMatch(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, dark := range []bool{false, true} {
			for _, size := range []int{14, 20} {
				for _, zoom := range []float32{1, 1.3, 2} {
					a, ps := openTestProject(t, "Header controls")
					a.mgr.cfg.cfg.Language = string(lang)
					a.mgr.cfg.cfg.InterfaceFontSize = size
					a.mgr.cfg.cfg.InterfaceScale = zoom
					if dark {
						a.mgr.cfg.cfg.Appearance = "Dark"
					}
					tab := openRequestTabs(t, ps, "Unsaved request")[0]
					tab.Dirty = true
					tt := ui.NewTester(headerView(a, ps), int(1200*zoom), int(160*zoom))
					tt.Advance(time.Second)
					env, ok := tt.Find("dev")
					if !ok {
						t.Fatal("environment trigger missing")
					}
					for _, label := range []string{a.interopMsg().ExportCURLMenuLabel, a.msg().NewRequest} {
						b, ok := tt.Find(label)
						if !ok {
							t.Fatalf("missing header action %q", label)
						}
						if math.Abs(float64(b.H-env.H)) > .1 || math.Abs(float64(b.Y-env.Y)) > .1 {
							t.Fatalf("%q=%+v env=%+v (lang=%s dark=%v font=%d zoom=%g)", label, b, env, lang, dark, size, zoom)
						}
					}
				}
			}
		}
	}
}

func TestHeaderExportOpensCURLFromUnsavedEditor(t *testing.T) {
	a, ps := openTestProject(t, "Header export")
	tab := openRequestTabs(t, ps, "Export request")[0]
	originalURL := tab.Entry.Request.HTTP.URL
	tab.URL = "https://api.example.com/unsaved"
	tab.Method = "POST"
	tab.QueryRows = []*KVRow{
		{ID: nextRowID(), Enabled: true, Name: "page", Value: "42"},
		{ID: nextRowID(), Enabled: false, Name: "disabled", Value: "hidden"},
		newBlankRow(),
	}
	tab.HeaderRows = []*KVRow{
		{ID: nextRowID(), Enabled: true, Name: "X-Export", Value: "draft"},
		{ID: nextRowID(), Enabled: true, Name: "Authorization", Value: "Bearer private-export-token"},
		newBlankRow(),
	}
	tab.Dirty = true
	tt := newHeaderTester(a, ps)
	tt.Frame()
	if err := tt.Click(a.interopMsg().ExportCURLMenuLabel); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st := a.Interop()
	if !st.ExportOpen || st.ExportKind != ExportKindRedactedCURL || st.ExportErr != "" {
		t.Fatalf("export did not open: %+v", st)
	}
	for _, want := range []string{"curl", "POST", "https://api.example.com/unsaved", "page=42", "X-Export: draft"} {
		if !strings.Contains(st.ExportPreviewText, want) {
			t.Fatalf("missing %q: %s", want, st.ExportPreviewText)
		}
	}
	for _, secret := range []string{"private-export-token", "disabled=hidden"} {
		if strings.Contains(st.ExportPreviewText, secret) {
			t.Fatalf("unexpected %q in export", secret)
		}
	}
	if !tab.Dirty || tab.Entry.Request.HTTP.URL != originalURL {
		t.Fatal("export saved or mutated the request")
	}
	// Existing export dialog retains both copy and file actions.
	modal := ui.NewTester(func(c *ui.Context) { a.applyTheme(c); a.InteropModals(c, c.Theme()) }, 1280, 860)
	modal.Frame()
	for _, label := range []string{a.interopMsg().CopyClipboardButton, a.interopMsg().SaveToFileButton} {
		if !modal.HasText(label) {
			t.Fatalf("export dialog missing %q", label)
		}
	}
}

func TestHeaderExportHiddenWithoutHTTPRequest(t *testing.T) {
	a, ps := openTestProject(t, "Header no request")
	tt := newHeaderTester(a, ps)
	tt.Frame()
	if tt.HasText(a.interopMsg().ExportHeaderButton) {
		t.Fatal("export shown without active request")
	}
	if _, err := ps.createWebSocketIn("", "Socket"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(a.interopMsg().ExportHeaderButton) {
		t.Fatal("cURL export shown for WebSocket")
	}
}

func TestHeaderExportPreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT for native renders")
	}
	for _, dark := range []bool{false, true} {
		a := setupPreviewProject(t, dark)
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		a.sidebarHidden = true
		a.ps.active = 0
		a.ps.activeTab().Dirty = true
		tt := ui.NewTester(a.View, 1290, 780)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("header-export-dark%v.png", dark))
		if err := tt.Click(a.interopMsg().ExportCURLMenuLabel); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("curl-export-dark%v.png", dark))
	}
}
