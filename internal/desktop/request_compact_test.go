package desktop

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func compactBodyFixture(t *testing.T) (*App, *Tab) {
	t.Helper()
	a, ps := openTestProject(t, "Request layout")
	tab := openRequestTabs(t, ps, "Create order")[0]
	tab.Method = "POST"
	tab.URL = "https://api.example.com/v1/orders"
	tab.Section = 3
	bs := ensureBodyState(tab, a)
	bs.modeIdx = uiBodyModeIndex(core.BodyJSON)
	bs.inlineJSON = "{\n  \"status\": \"pending\",\n  \"limit\": 20\n}"
	bs.markMutated(tab)
	if err := ps.saveTab(tab); err != nil {
		t.Fatal(err)
	}
	return a, tab
}

func compactBodyTester(a *App, tab *Tab, w, h int, zoom float32) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetZoom(zoom)
		ui.Column(c).Padding(16).Gap(4).Fill().Children(func() { a.renderBodyEditor(c, c.Theme(), tab) })
	}, w, h)
}

func TestRequestCompactConfigurationGeometry(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, zoom := range []float32{1, 1.5, 2} {
			for _, width := range []int{1280, 800, 640} {
				t.Run(fmt.Sprintf("%s/%g/%d", lang, zoom, width), func(t *testing.T) {
					a, tab := compactBodyFixture(t)
					a.mgr.cfg.cfg.Language = string(lang)
					tt := compactBodyTester(a, tab, width, 700, zoom)
					tt.Advance(time.Second)
					typeSelect, ok := tt.Find("body-type-select")
					if !ok {
						t.Fatal("body type select missing")
					}
					source, ok := tt.Find("body-source-select")
					if !ok {
						t.Fatal("source selection missing")
					}
					bar, _ := tt.Find("body-configuration")
					for name, r := range map[string]ui.Rect{"type": typeSelect, "source": source} {
						if math.Abs(float64(r.H-28*zoom)) > .5 {
							t.Fatalf("%s height=%g, want %g", name, r.H, 28*zoom)
						}
						if r.X < 0 || r.X+r.W > float32(width) {
							t.Fatalf("%s overflow %+v width=%d", name, r, width)
						}
					}
					if width == 1280 && zoom == 1 && math.Abs(float64(typeSelect.Y-source.Y)) > .5 {
						t.Fatal("wide pane should put type and source on one line")
					}
					if bar.H > 112*zoom {
						t.Fatalf("configuration not compact: %+v", bar)
					}
					payload, ok := tt.Find("body-payload-editor")
					if !ok || payload.Y < bar.Y+bar.H || payload.H <= 0 {
						t.Fatalf("payload clipped by toolbar: bar=%+v editor=%+v", bar, payload)
					}
				})
			}
		}
	}
}

func chooseCompactBodyType(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click("body-type-select"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
}

func TestRequestCompactConfigurationSwitchesPreserveDrafts(t *testing.T) {
	a, tab := compactBodyFixture(t)
	tt := compactBodyTester(a, tab, 1000, 800, 1)
	original := ensureBodyState(tab, a).inlineJSON
	// Real source switch, rather than directly assigning indexes.
	if err := tt.Click(a.bodyMsg().SourceProjectFile); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	bs := ensureBodyState(tab, a)
	if bs.textSource != bodySourceProjectFile {
		t.Fatal("source selection did not change")
	}
	if err := tt.Click(a.bodyMsg().SourceInline); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if bs.inlineJSON != original || tab.bodyEditor == nil || tab.bodyEditor.Buffer.String() != original {
		t.Fatal("source switch lost inline draft")
	}
	for _, tc := range []struct{ label, kind string }{
		{a.bodyMsg().ModeXML, core.BodyXML}, {a.bodyMsg().ModeText, core.BodyText},
		{a.bodyMsg().ModeURLEncoded, core.BodyURLEncoded}, {a.bodyMsg().ModeMultipart, core.BodyFormData},
		{a.bodyMsg().ModeBinary, core.BodyBinary}, {a.bodyMsg().ModeNone, core.BodyNone},
		{a.bodyMsg().ModeJSON, core.BodyJSON},
	} {
		chooseCompactBodyType(t, tt, tc.label)
		if bs.currentKind() != tc.kind || !tab.Dirty {
			t.Fatalf("type selection %s failed: %s", tc.label, bs.currentKind())
		}
	}
	if bs.inlineJSON != original || tab.bodyEditor == nil || tab.bodyEditor.Buffer.String() != original {
		t.Fatal("type round-trip lost JSON draft")
	}
	if err := a.ps.saveTab(tab); err != nil {
		t.Fatal(err)
	}
	loaded, err := core.OpenProject(a.ps.project.Dir)
	if err != nil {
		t.Fatal(err)
	}
	saved := loaded.Requests[tab.Entry.Request.ID]
	if saved == nil || core.BodyEditText(saved.Request.HTTP.Body) != original {
		t.Fatal("compact UI did not persist original payload")
	}
}

func TestRequestMethodChevronAndURLSpacing(t *testing.T) {
	for _, method := range []string{"GET", "POST", "OPTIONS", "PROPFIND", "VERY-LONG-CUSTOM-METHOD"} {
		for _, zoom := range []float32{1, 1.5, 2} {
			a, tab := compactBodyFixture(t)
			tab.Method = method
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetZoom(zoom)
				ui.Column(c).Padding(16).Children(func() { a.urlGroup(c, c.Theme(), tab) })
			}, 1200, 1000)
			tt.Frame()
			picker, _ := tt.Find("request method picker")
			arrow, _ := tt.Find("request method chevron")
			divider, _ := tt.Find("method separator")
			surface, _ := tt.Find("request URL surface")
			group, _ := tt.Find("request URL group")
			if math.Abs(float64(picker.X+picker.W-arrow.X-arrow.W-12*zoom)) > .5 {
				t.Fatalf("%s arrow not right aligned: picker=%+v arrow=%+v", method, picker, arrow)
			}
			if surface.X-divider.X-divider.W < 8*zoom-.5 {
				t.Fatalf("URL surface touches divider: %+v %+v", surface, divider)
			}
			if math.Abs(float64(divider.H-24*zoom)) > .5 || math.Abs(float64(divider.Y-group.Y-8*zoom)) > .5 {
				t.Fatalf("divider not inset: %+v group=%+v", divider, group)
			}
			if math.Abs(float64(group.H-40*zoom)) > .5 || math.Abs(float64(surface.H-28*zoom)) > .5 {
				t.Fatalf("URL geometry unexpected: group=%+v surface=%+v", group, surface)
			}
			if err := tt.Click("request method picker"); err != nil {
				t.Fatal(err)
			}
			if !tt.HasText(a.bodyMsg().CustomMethodMenu) {
				t.Fatal("custom method entry lost")
			}
			if err := tt.Click("PATCH"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if tab.Method != "PATCH" || !tab.Dirty {
				t.Fatal("method menu no longer changes method")
			}
		}
	}
}

func TestRequestCompactNativePreviews(t *testing.T) {
	if os.Getenv("PREVIEW_OUT") == "" {
		t.Skip("set PREVIEW_OUT to export native request renders")
	}
	for _, dark := range []bool{false, true} {
		a, tab := compactBodyFixture(t)
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		if dark {
			a.mgr.cfg.setAppearance("Dark")
		} else {
			a.mgr.cfg.setAppearance("Light")
		}
		tab.Resp = &core.ExecResult{Status: 200, Proto: "HTTP/2.0", Duration: 113 * time.Millisecond, Body: []byte(previewBody), Pretty: previewBody, BodySize: int64(len(previewBody))}
		tt := ui.NewTester(a.View, 1320, 860)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("request-compact-dark%v.png", dark))
		a.mgr.cfg.cfg.InterfaceScale = 1.3
		tt = ui.NewTester(a.View, 1280, 900)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("request-compact-1.3-dark%v.png", dark))
	}
}

func TestRequestCompactKeyboardTypeAndBinarySource(t *testing.T) {
	a, tab := compactBodyFixture(t)
	tt := compactBodyTester(a, tab, 1200, 900, 1)
	if err := tt.Click("body-type-select"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	bs := ensureBodyState(tab, a)
	if bs.currentKind() != core.BodyBinary {
		t.Fatal("keyboard did not select binary")
	}
	if err := tt.Click(a.bodyMsg().SourceLocalFile); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if bs.binSource != binSourceLocalFile || !tt.HasText(a.bodyMsg().LocalSlotLabel) {
		t.Fatal("binary local mapping no longer reachable")
	}
	if err := tt.Click(a.bodyMsg().SourceProjectFile); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if bs.binSource != binSourceProjectFile || !tt.HasText(a.bodyMsg().ProjectFileLabel) {
		t.Fatal("binary project file no longer reachable")
	}
	if err := tt.Click("body-type-select"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if bs.currentKind() != core.BodyNone {
		t.Fatal("Home did not select no body")
	}
	if _, ok := tt.Find("body-source-select"); ok {
		t.Fatal("no-body mode should not retain source control")
	}
}
