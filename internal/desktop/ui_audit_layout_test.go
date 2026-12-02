package desktop

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Real application entry points, not component-only mocks. Actions must stay
// inside the logical dialog viewport at both content zooms and large UI fonts.
func TestUIAuditToolDialogsKeepCloseReachable(t *testing.T) {
	cases := []struct {
		name  string
		open  func(*testing.T, *App)
		close func(*App) string
	}{
		{"sdk", func(t *testing.T, a *App) { a.OpenSDKModal() }, func(a *App) string { return "tool-dialog-close" }},
		{"snippet", func(t *testing.T, a *App) { a.OpenSnippetModal() }, func(a *App) string { return "tool-dialog-close" }},
		{"import", func(t *testing.T, a *App) { a.OpenImportCURLModal() }, func(a *App) string { return "tool-dialog-close" }},
		{"openapi", func(t *testing.T, a *App) { a.OpenOpenAPIModal(0) }, func(a *App) string { return "openapi-shell-close" }},
		{"runner", func(t *testing.T, a *App) { a.OpenRunner() }, func(a *App) string { return a.runnerMsg().Close }},
		{"assertions", func(t *testing.T, a *App) { a.OpenRunnerEditor() }, func(a *App) string { return a.runnerEditorMsg().Close }},
		{"suite", func(t *testing.T, a *App) { a.OpenSuiteEditor() }, func(a *App) string { return a.suiteEditorMsg().Close }},
		{"mock", func(t *testing.T, a *App) { a.OpenMockServer() }, func(a *App) string { return mockT(a, "mock.action.close") }},
		{"performance", func(t *testing.T, a *App) { a.OpenPerformance() }, func(a *App) string { return a.perfMsg().Close }},
	}
	for _, tc := range cases {
		for _, size := range [][2]int{{1440, 1000}, {1024, 720}, {800, 640}} {
			for _, zoom := range []float32{1, 2} {
				t.Run(fmt.Sprintf("%s/%dx%d/%g", tc.name, size[0], size[1], zoom), func(t *testing.T) {
					a := setupPreviewProject(t, false)
					a.mgr.cfg.cfg.InterfaceScale = zoom
					a.mgr.cfg.cfg.InterfaceFontSize = 20
					tc.open(t, a)
					tt := ui.NewTester(a.View, size[0], size[1])
					tt.Advance(time.Second)
					r, ok := tt.Find(tc.close(a))
					if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+.5 || r.Y+r.H > float32(size[1])+.5 {
						t.Fatalf("close not visible: %+v", r)
					}
					if content, ok := tt.Find("tool-dialog-scroll"); ok {
						if content.H < 24*zoom || content.X < 0 || content.X+content.W > float32(size[0])+.5 {
							t.Fatalf("no useful body viewport %+v", content)
						}
					}
					if out := os.Getenv("ATLAS_OUT"); out != "" && size[0] == 800 && zoom == 2 {
						writeRGBA(t, tt.Image(), filepath.Join(out, "06-responsive"), tc.name+"-800-zoom2-ui20.png")
					}
					if err := tt.Click(tc.close(a)); err != nil {
						t.Fatal(err)
					}
					tt.Advance(time.Second)
					if tc.name == "suite" && a.suiteEditorState(false).confirmDiscard {
						if err := tt.Click(a.suiteEditorMsg().Discard); err != nil {
							t.Fatal(err)
						}
						tt.Advance(time.Second)
					}
					if r, ok := tt.Find(tc.close(a)); ok && r.W > 0 && r.H > 0 {
						t.Fatalf("close action did not dismiss %s: %+v", tc.name, r)
					}
				})
			}
		}
	}
}

func TestUIAuditEnvironmentFooterAndFieldAlignment(t *testing.T) {
	for _, zoom := range []float32{1, 2} {
		a, ps := openTestProject(t, "Environment layout")
		a.mgr.cfg.cfg.InterfaceScale = zoom
		a.mgr.cfg.cfg.InterfaceFontSize = 20
		a.openNewEnvironment()
		e := ps.envUI
		e.varRows = []*envVarRow{{ID: nextRowID(), Key: "key1", Value: "value1"}, {ID: nextRowID()}}
		tt := ui.NewTester(a.View, 800, 640)
		tt.Advance(time.Second)
		save, ok := tt.Find(a.msg().Save)
		if !ok || save.H <= 0 || save.Y+save.H > 640 {
			t.Fatalf("save not in fixed footer: %+v", save)
		}
		viewport, _ := tt.Find("environment-editor-scroll")
		if viewport.H < 40*zoom {
			t.Fatalf("no usable environment scroll: %+v", viewport)
		}
		// Cancel on a dirty draft must still offer explicit discard, not silently
		// dismiss it as a side effect of a layout migration.
		if err := tt.Click(a.msg().Cancel); err != nil {
			t.Fatal(err)
		}
		if !e.confirmDiscard || !e.open {
			t.Fatal("environment cancellation behavior changed")
		}
	}
}

func TestUIAuditLongToolBodyCanScrollWithoutMovingClose(t *testing.T) {
	for _, name := range []string{"sdk", "snippet", "import", "mock", "assertions", "runner", "performance", "suite"} {
		t.Run(name, func(t *testing.T) {
			a := setupPreviewProject(t, false)
			a.mgr.cfg.cfg.InterfaceScale = 2
			a.mgr.cfg.cfg.InterfaceFontSize = 20
			switch name {
			case "sdk":
				a.OpenSDKModal()
			case "snippet":
				a.OpenSnippetModal()
			case "import":
				a.OpenImportModal(ImportSourcePostman)
			case "mock":
				a.OpenMockServer()
			case "assertions":
				a.OpenRunnerEditor()
			case "runner":
				a.OpenRunner()
			case "performance":
				a.OpenPerformance()
			case "suite":
				a.OpenSuiteEditor()
			}
			closeKey := "tool-dialog-close"
			switch name {
			case "mock":
				closeKey = mockT(a, "mock.action.close")
			case "assertions":
				closeKey = a.runnerEditorMsg().Close
			case "runner":
				closeKey = a.runnerMsg().Close
			case "performance":
				closeKey = a.perfMsg().Close
			case "suite":
				closeKey = a.suiteEditorMsg().Close
			}
			tt := ui.NewTester(a.View, 800, 640)
			tt.Advance(time.Second)
			before, _ := tt.Find(closeKey)
			firstPixels := append([]byte(nil), tt.Image().Pix...)
			vp, ok := tt.Find("tool-dialog-scroll")
			if !ok || vp.H <= 0 {
				t.Fatal("missing real body scroll")
			}

			tt.Scroll(vp.X+vp.W/2, vp.Y+vp.H/2, 0, 10000)
			tt.Advance(time.Second)
			after, _ := tt.Find(closeKey)
			if bytes.Equal(firstPixels, tt.Image().Pix) {
				t.Fatal("wheel did not scroll the long body")
			}
			if before != after {
				t.Fatalf("scroll displaced header: %+v %+v", before, after)
			}
			if out := os.Getenv("ATLAS_OUT"); out != "" {
				writeRGBA(t, tt.Image(), filepath.Join(out, "06-responsive"), name+"-scrolled-800-zoom2-ui20.png")
			}
			// Text list includes offscreen contents, so interaction and changed raster
			// are what prove actual scrolling; do not compare Find-only item geometry.
			if err := tt.Click(closeKey); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if name == "suite" && a.suiteEditorState(false).confirmDiscard {
				tt.Click(a.suiteEditorMsg().Discard)
				tt.Advance(time.Second)
			}
			if r, ok := tt.Find(closeKey); ok && r.W > 0 && r.H > 0 {
				t.Fatal("close not actually hit")
			}
		})
	}
}

func TestUIAuditEnvironmentRowsReserveEqualValueColumns(t *testing.T) {
	a, ps := openTestProject(t, "Column alignment")
	populated := &envVarRow{ID: nextRowID(), Key: "key1", Value: "value1"}
	blank := &envVarRow{ID: nextRowID()}
	e := &environmentEditor{varRows: []*envVarRow{populated, blank}}
	for _, font := range []int{11, 14, 20} {
		a.mgr.cfg.cfg.InterfaceFontSize = font

		tt := ui.NewTester(func(c *ui.Context) {
			applyAppearance(c, a.mgr.cfg)
			ui.Column(c).Width(600).Gap(8).Children(func() {
				row := ui.Column(c).FillWidth()
				row.Children(func() { e.envVarRow(c, c.Theme(), ps, populated, a.msg()) })
				row = ui.Column(c).FillWidth()
				row.Children(func() { e.envVarRow(c, c.Theme(), ps, blank, a.msg()) })
			})
		}, 640, 300)
		// Inputs have stable row-specific labels; the populated row has a delete
		// action while the empty row has an equal-size blank reservation.
		filled, ok := tt.Find("env-value:" + populated.ID)
		empty, found := tt.Find("env-value:" + blank.ID)
		if !ok || !found || filled.W <= 0 || empty.W <= 0 {
			t.Fatalf("value cells unavailable: %+v %+v", filled, empty)
		}
		if filled.X != empty.X || filled.W != empty.W {
			t.Fatalf("font%d uneven value columns: %+v %+v", font, filled, empty)
		}
	}
}
