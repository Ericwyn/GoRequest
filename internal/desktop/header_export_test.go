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
					for _, label := range []string{a.interopMsg().ExportHeaderTooltip, a.msg().NewRequest} {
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
	if err := tt.Click(a.interopMsg().ExportHeaderButton); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	st := a.Interop()
	if !st.ExportOpen || st.ExportKind != ExportKindCURL || st.ExportErr != "" {
		t.Fatalf("export did not open: %+v", st)
	}
	if st.ExportCURLRedact {
		t.Fatal("cURL redaction must start unchecked")
	}
	for _, want := range []string{"curl", "POST", "https://api.example.com/unsaved", "page=42", "X-Export: draft"} {
		if !strings.Contains(st.ExportPreviewText, want) {
			t.Fatalf("missing %q: %s", want, st.ExportPreviewText)
		}
	}
	if !strings.Contains(st.ExportPreviewText, "private-export-token") {
		t.Fatalf("default cURL export should be unredacted: %s", st.ExportPreviewText)
	}
	if strings.Contains(st.ExportPreviewText, "disabled=hidden") {
		t.Fatal("disabled query row leaked into export")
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

	// The read-only code preview supports text selection, and selecting a range
	// exposes a dedicated copy-selection action instead of forcing a full copy.
	modal.Click("export-preview-text")
	modal.Key(ui.Cmd, ui.KeyA)
	modal.Frame()
	if !modal.HasText(a.interopMsg().CopySelectionButton) {
		t.Fatalf("copy-selection action missing; texts=%v", modal.Texts())
	}
	if err := modal.Click(a.interopMsg().CopySelectionButton); err != nil {
		t.Fatal(err)
	}
	modal.Frame()
	if st.ExportNotice == "" {
		t.Fatal("copy-selection action did not confirm the copy")
	}
	if err := modal.Click(a.interopMsg().RedactCURL); err != nil {
		t.Fatal(err)
	}
	modal.Frame()
	if !st.ExportCURLRedact || strings.Contains(st.ExportPreviewText, "private-export-token") {
		t.Fatalf("redaction toggle did not scrub cURL: redact=%v text=%s", st.ExportCURLRedact, st.ExportPreviewText)
	}
}

func TestHeaderExportButtonSitsBeforeEnvironment(t *testing.T) {
	a, ps := openTestProject(t, "Header order")
	openRequestTabs(t, ps, "Order request")
	tt := newHeaderTester(a, ps)
	tt.Frame()
	export, ok := tt.Find(a.interopMsg().ExportHeaderButton)
	if !ok {
		t.Fatal("export action missing")
	}
	env, ok := tt.Find("dev")
	if !ok {
		t.Fatal("environment trigger missing")
	}
	if export.X+export.W > env.X {
		t.Fatalf("export should precede environment: export=%+v env=%+v", export, env)
	}
}

func TestCodeGenerationIsSeparateFromCollectionExport(t *testing.T) {
	a, ps := openTestProject(t, "Code generation")
	openRequestTabs(t, ps, "Generate this request")

	tt := newHeaderTester(a, ps)
	tt.Frame()
	if !tt.HasText(a.interopMsg().ExportHeaderButton) {
		t.Fatalf("generate-code entry missing: %v", tt.Texts())
	}
	if err := tt.Click(a.interopMsg().ExportHeaderButton); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	code := ui.NewTester(a.InteropView, 1280, 860)
	code.Frame()
	if a.Interop().ExportKind != ExportKindCURL {
		t.Fatalf("code generation opened wrong mode: %d", a.Interop().ExportKind)
	}
	if !code.HasText(a.interopMsg().CodeModalTitle) {
		t.Fatalf("code generation title missing: %v", code.Texts())
	}
	for _, packageLabel := range []string{a.interopMsg().ExportKindPostmanCol, a.interopMsg().ExportKindPortableProj} {
		if code.HasText(packageLabel) {
			t.Fatalf("package format %q leaked into code generation", packageLabel)
		}
	}
	if !code.HasText("export-preview-text") {
		t.Fatalf("code preview missing: %v", code.Texts())
	}

	a.Interop().ExportOpen = false
	a.OpenExportModal(ExportKindPortableProj)
	pkg := ui.NewTester(a.InteropView, 1280, 860)
	pkg.Frame()
	if !pkg.HasText(a.interopMsg().ExportModalTitle) {
		t.Fatalf("collection export title missing: %v", pkg.Texts())
	}
	for _, codeLabel := range []string{a.interopMsg().RedactCURL, a.interopMsg().CodeLanguageLabel} {
		if pkg.HasText(codeLabel) {
			t.Fatalf("code-generation control %q leaked into collection export", codeLabel)
		}
	}
	for _, packageLabel := range []string{a.interopMsg().ExportGroupSingle, a.interopMsg().ExportGroupBulk, a.interopMsg().ExportKindPortableProj} {
		if !pkg.HasText(packageLabel) {
			t.Fatalf("collection export missing %q: %v", packageLabel, pkg.Texts())
		}
	}
}

func TestExportModalStaysUsableAtLargeFontAndCompactWindow(t *testing.T) {
	for _, zoom := range []float32{1, 2} {
		for _, size := range []int{14, 20} {
			a, ps := openTestProject(t, "Export layout")
			a.mgr.cfg.cfg.InterfaceScale = zoom
			a.mgr.cfg.cfg.InterfaceFontSize = size
			openRequestTabs(t, ps, "Export layout")
			a.OpenExportCURLForActiveRequest()
			tt := ui.NewTester(a.InteropView, int(900*zoom), int(640*zoom))
			tt.Advance(time.Second)
			windowW, windowH := float32(900*zoom), float32(640*zoom)
			for _, label := range []string{a.interopMsg().CopyClipboardButton, a.interopMsg().SaveToFileButton, a.interopMsg().CloseButton, "export-preview-text"} {
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > windowW || r.Y+r.H > windowH {
					t.Fatalf("%q inaccessible at font=%d zoom=%g: %+v", label, size, zoom, r)
				}
			}
			if err := tt.Click(a.interopMsg().CloseButton); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.Interop().ExportOpen {
				t.Fatalf("close did not work at font=%d zoom=%g", size, zoom)
			}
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
		if err := tt.Click(a.interopMsg().ExportHeaderButton); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("curl-export-dark%v.png", dark))
		a.Interop().ExportOpen = false
		a.OpenExportModal(ExportKindPortableProj)
		tt.Frame()
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("collection-export-dark%v.png", dark))
		a.Interop().ExportOpen = false
		a.OpenImportCURLModal()
		a.Interop().CURLInput = "curl -X POST https://api.example.com/v1/items \\\n  -H 'Authorization: Bearer example' \\\n  -H 'Content-Type: application/json' \\\n  -d '{\"name\":\"demo\"}'"
		tt.Frame()
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("curl-import-dark%v.png", dark))
	}
}
