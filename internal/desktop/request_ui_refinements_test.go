package desktop

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

func TestInterfaceFontSizeIndependentAndPersistent(t *testing.T) {
	cfg := newConfigStore(filepath.Join(t.TempDir(), "config.json"))
	if cfg.interfaceFontSize() != int(uikit.DefaultUIFontSize()) {
		t.Fatal("default UI size changed")
	}
	for _, size := range interfaceFontSizes {
		if err := cfg.setInterfaceFontSize(size); err != nil {
			t.Fatal(err)
		}
		if newConfigStore(cfg.path).interfaceFontSize() != size {
			t.Fatal("UI size not persisted")
		}
	}
	if err := cfg.setInterfaceFontSize(99); err == nil {
		t.Fatal("invalid size accepted")
	}
	if err := cfg.setInterfaceFontSize(0); err != nil {
		t.Fatal(err)
	}
	if cfg.interfaceFontSize() != int(uikit.DefaultUIFontSize()) {
		t.Fatal("default reset failed")
	}
	a, tab := compactBodyFixture(t)
	tt := ui.NewTester(a.View, 1280, 900)
	tt.Advance(time.Second)
	label, _ := tt.Find(a.msg().ParamsTab)
	row, _ := tt.Find("tree-row:req:" + tab.Entry.Request.ID)
	editorFont, zoom := tab.bodyEditor.Font, a.mgr.cfg.interfaceScale()
	if err := a.mgr.cfg.setInterfaceFontSize(18); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	enlarged, _ := tt.Find(a.msg().ParamsTab)
	nextRow, _ := tt.Find("tree-row:req:" + tab.Entry.Request.ID)
	if enlarged.W <= label.W || nextRow.H != row.H {
		t.Fatalf("UI text size changed control geometry or failed: %v/%v row %v/%v", label, enlarged, row, nextRow)
	}
	if tab.bodyEditor.Font != editorFont || a.mgr.cfg.interfaceScale() != zoom {
		t.Fatal("UI font size changed code font or zoom")
	}
	// Exercise actual font-size picker including default reset.
	options := ui.NewTester(func(c *ui.Context) {
		applyAppearance(c, a.mgr.cfg)
		ui.Column(c).Fill().Children(func() { fontSettingsGroup(c, uikit.PaletteFor(c.Theme()), a.mgr.cfg, nil) })
	}, 700, 900)
	if err := options.Click("interface-font-size"); err != nil {
		t.Fatal(err)
	}
	options.Key(0, ui.KeyHome)
	options.Key(0, ui.KeyDown)
	options.Key(0, ui.KeyEnter)
	options.Frame()
	if a.mgr.cfg.interfaceFontSize() != 11 {
		t.Fatalf("UI size selection not applied: %d", a.mgr.cfg.interfaceFontSize())
	}
}

func TestSidebarLongNamesEllipsisAndTooltip(t *testing.T) {
	a, ps := openTestProject(t, "Long names")
	name := "openai response 本地联调接口-with-a-very-long-name-that-must-never-wrap"
	e, err := ps.project.NewRequest("", name)
	if err != nil {
		t.Fatal(err)
	}
	e.Request.HTTP.URL = "https://api.example.com/v1/responses"
	for _, zoom := range []float32{1, 1.3, 2} {
		a.mgr.cfg.cfg.InterfaceScale = zoom
		tt := ui.NewTester(a.View, 1200, 900)
		tt.Advance(time.Second)
		r, ok := tt.Find(name)
		row, _ := tt.Find("tree-row:req:" + e.Request.ID)
		if !ok || r.W <= 0 || r.H > row.H || r.X+r.W > row.X+row.W+.5 {
			t.Fatalf("long name wraps or escapes row: name=%+v row=%+v", r, row)
		}
		tip := requestRowTooltip(e)
		if tip != name+"\n-------\nGET https://api.example.com/v1/responses" {
			t.Fatalf("bad tooltip: %q", tip)
		}
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(time.Second)
		if !tt.HasText(tip) {
			t.Fatalf("full name/request tooltip not shown: %v", tt.Texts())
		}
	}
}

func headerLayoutFixture(t *testing.T) (*App, *Tab) {
	t.Helper()
	a, tab := compactBodyFixture(t)
	tab.Section = 2
	tab.HeaderRows = []*KVRow{{ID: nextRowID(), Enabled: true, Name: "Authorization", Value: "Bearer {{secret.token}}"}, {ID: nextRowID(), Enabled: true, Name: "Content-Type", Value: "application/json"}, newBlankRow()}
	return a, tab
}

func TestHeaderSummaryPopupAndEqualValueWidths(t *testing.T) {
	for _, zoom := range []float32{1, 1.3, 2} {
		a, tab := headerLayoutFixture(t)
		a.mgr.cfg.cfg.InterfaceScale = zoom
		tt := ui.NewTester(a.View, 1600, 1600)
		tt.Advance(time.Second)
		if tt.HasText("Go-http-client/1.1") || tt.HasText("Content-Length") {
			t.Fatal("automatic headers still take permanent table space")
		}
		summary, _ := tt.Find("auto-headers-summary")
		if math.Abs(float64(summary.H-28*zoom)) > .5 {
			t.Fatalf("summary not compact: %+v", summary)
		}
		var x, w float32
		for i, row := range tab.HeaderRows {
			r, ok := tt.Find("kv-value:" + row.ID)
			if !ok || r.W <= 0 {
				t.Fatalf("header row %d missing zoom %g rect=%+v texts=%v", i, zoom, r, tt.Texts())
			}
			if i == 0 {
				x, w = r.X, r.W
			} else if math.Abs(float64(r.X-x)) > .5 || math.Abs(float64(r.W-w)) > .5 {
				t.Fatalf("header Value widths differ at zoom %g: %+v expected x=%g width=%g", zoom, r, x, w)
			}
		}
		if err := tt.Click("auto-headers-summary"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tab.autoHeadersOpen || !tt.HasText("Content-Length") {
			t.Fatal("automatic headers popup missing")
		}
		if err := tt.Click("auto-header:User-Agent"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !core.AutoHeaderDisabled(tab.DisabledAutoHeaders, "User-Agent") || !tab.Dirty {
			t.Fatal("auto header checkbox not connected to request")
		}
		if err := tt.Click("auto-headers-done"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tab.autoHeadersOpen {
			t.Fatal("popup did not close")
		}
		if err := a.ps.saveTab(tab); err != nil {
			t.Fatal(err)
		}
		loaded, err := core.OpenProject(a.ps.project.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if !core.AutoHeaderDisabled(loaded.Requests[tab.Entry.Request.ID].Request.HTTP.DisabledAutoHeaders, "User-Agent") {
			t.Fatal("header policy not saved")
		}
	}
}

func TestHeaderDetailsUseEncodedBodyAndNeverShowCredentials(t *testing.T) {
	a, tab := headerLayoutFixture(t)
	tab.HeaderRows = []*KVRow{newBlankRow()}
	values := a.autoHeaderValues(tab)
	_, plan, err := a.buildTabPlan(context.Background(), tab)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range values {
		if h[0] == "Content-Length" && h[1] != fmt.Sprint(len(plan.Body)) {
			t.Fatalf("length not from encoded body: %v body=%d", h, len(plan.Body))
		}
	}
	tab.HeaderRows = []*KVRow{{ID: nextRowID(), Enabled: true, Name: "User-Agent", Value: "secret-agent-value"}, newBlankRow()}
	values = a.autoHeaderValues(tab)
	for _, h := range values {
		if strings.Contains(h[1], "secret-agent-value") {
			t.Fatal("manual sensitive header value leaked into defaults preview")
		}
	}
}

func TestRequestUIRefinementPreviews(t *testing.T) {
	if os.Getenv("PREVIEW_OUT") == "" {
		t.Skip("set PREVIEW_OUT for native layout captures")
	}
	for _, dark := range []bool{false, true} {
		a, tab := headerLayoutFixture(t)
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		a.mgr.cfg.cfg.InterfaceScale = 1.3
		if dark {
			a.mgr.cfg.setAppearance("Dark")
		} else {
			a.mgr.cfg.setAppearance("Light")
		}
		if _, err := a.ps.project.NewRequest("", "openai response本地开发调试-with-a-long-name"); err != nil {
			t.Fatal(err)
		}
		tt := ui.NewTester(a.View, 1500, 1000)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("headers-collapsed-dark%v.png", dark))
		if err := tt.Click("auto-headers-summary"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("headers-popup-dark%v.png", dark))
		if !tab.autoHeadersOpen {
			t.Fatal("preview popup missing")
		}
		if err := tt.Click("auto-headers-done"); err != nil {
			t.Fatal(err)
		}
		if err := a.mgr.cfg.setInterfaceFontSize(18); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("headers-ui18-dark%v.png", dark))
	}
}

func TestAutomaticHeaderPopupSmallWindowAndLargeUIFont(t *testing.T) {
	for _, zoom := range []float32{1, 2} {
		for _, size := range []int{11, 18, 20} {
			a, tab := headerLayoutFixture(t)
			a.mgr.cfg.cfg.InterfaceScale = zoom
			if err := a.mgr.cfg.setInterfaceFontSize(size); err != nil {
				t.Fatal(err)
			}
			tab.autoHeadersOpen = true
			tt := ui.NewTester(a.View, 800, 640)
			tt.Advance(time.Second)
			done, ok := tt.Find("auto-headers-done")
			if !ok || done.W <= 0 || done.H <= 0 || done.X < 0 || done.Y < 0 || done.X+done.W > 800 || done.Y+done.H > 640 {
				t.Fatalf("font %d zoom %g close inaccessible: %+v", size, zoom, done)
			}
			if err := tt.Click("auto-headers-done"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if tab.autoHeadersOpen {
				t.Fatal("modal close did not act")
			}
		}
	}
}

func TestAutomaticHeaderUIToggleSendsAndReloads(t *testing.T) {
	var gotUA, gotEncoding string
	var length int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		gotUA = r.Header.Get("User-Agent")
		gotEncoding = r.Header.Get("Accept-Encoding")
		length = r.ContentLength
		w.WriteHeader(204)
	}))
	defer srv.Close()
	a, tab := headerLayoutFixture(t)
	tab.URL = srv.URL
	tab.HeaderRows = []*KVRow{newBlankRow()}
	tt := ui.NewTester(a.View, 1280, 900)
	tt.Advance(time.Second)
	if err := tt.Click("auto-headers-summary"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"User-Agent", "Accept-Encoding", "Content-Length"} {
		if err := tt.Click("auto-header:" + name); err != nil {
			t.Fatal(err)
		}
	}
	if err := tt.Click("auto-headers-done"); err != nil {
		t.Fatal(err)
	}
	if err := a.ps.saveTab(tab); err != nil {
		t.Fatal(err)
	}
	a.ps.reloadRequestTab(tab)
	if len(tab.DisabledAutoHeaders) != 3 {
		t.Fatal("toggle state lost after reload")
	}
	_, plan, err := a.buildTabPlan(context.Background(), tab)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := core.Execute(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	if gotUA != "" || gotEncoding != "" || length != -1 {
		t.Fatalf("UI toggles not respected on wire: ua=%q encoding=%q length=%d", gotUA, gotEncoding, length)
	}
}

func TestInterfaceFontSizeSaveFailureAndSmallSettings(t *testing.T) {
	cfg := newConfigStore(t.TempDir())
	if err := cfg.setInterfaceFontSize(18); err == nil || cfg.cfg.InterfaceFontSize != 0 {
		t.Fatal("failed save changed UI font preference")
	}
	for _, zoom := range []float32{1, 2} {
		m, _ := newTestManager(t)
		m.cfg.cfg.InterfaceScale = zoom
		m.showWelcome("")
		w := m.welcome
		w.showSettings = true
		tt := ui.NewTester(w.view, 560, 360)
		tt.Advance(time.Second)
		revealFontControl(t, tt, "interface-font-size")
		if err := tt.Click("interface-font-size"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyHome)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if m.cfg.interfaceFontSize() != 11 {
			t.Fatal("font-size dropdown failed in small settings")
		}
		if err := tt.Click(w.msg().Done); err != nil {
			t.Fatal(err)
		}
		if w.showSettings {
			t.Fatal("font-size change hid Done")
		}
	}
}

func TestAutomaticHeaderSummaryMasterCheckbox(t *testing.T) {
	a, tab := headerLayoutFixture(t)
	tt := ui.NewTester(a.View, 1280, 900)
	tt.Advance(time.Second)
	if len(tab.DisabledAutoHeaders) != 0 {
		t.Fatal("defaults should start selected")
	}
	if err := tt.Click("auto-headers-enable"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, name := range []string{"User-Agent", "Accept-Encoding", "Content-Length"} {
		if !core.AutoHeaderDisabled(tab.DisabledAutoHeaders, name) {
			t.Fatalf("master disable missed %s", name)
		}
	}
	if core.AutoHeaderDisabled(tab.DisabledAutoHeaders, "Host") {
		t.Fatal("master toggle disabled required Host")
	}
	if err := tt.Click("auto-headers-enable"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(tab.DisabledAutoHeaders) != 0 {
		t.Fatal("master checkbox did not enable defaults")
	}
}
