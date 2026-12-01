package desktop

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

func TestSidebarScrollEdgesKeepRailBackground(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, zoom := range []float32{1, 1.3, 2} {
			t.Run(fmt.Sprintf("dark%v/%g", dark, zoom), func(t *testing.T) {
				a, ps := openTestProject(t, "Scroll edges")
				a.mgr.cfg.cfg.InterfaceScale = zoom
				if dark {
					a.mgr.cfg.setAppearance("Dark")
				} else {
					a.mgr.cfg.setAppearance("Light")
				}
				for i := 0; i < 60; i++ {
					if _, err := ps.project.NewRequest("", fmt.Sprintf("Request %02d", i)); err != nil {
						t.Fatal(err)
					}
				}
				tt := ui.NewTester(a.View, 1100, 820)
				tt.Advance(time.Second)
				viewport, ok := tt.Find(a.msg().ProjectContents)
				if !ok || viewport.H <= 0 || a.navScroll.MaxY <= 0 {
					t.Fatalf("tree is not scrollable: viewport=%+v state=%+v", viewport, a.navScroll)
				}
				p := uikit.PaletteFor(nil)
				if dark {
					p = uikit.PaletteFor(ui.DarkTheme())
				}
				check := func(stage string) {
					t.Helper()
					tt.Move(1000, 780)
					tt.Advance(time.Second)
					img := tt.Image()
					// Sample the empty left gutter, not text, selected rows or the scrollbar.
					// A boundary hairline may occupy one DIP; the remaining 18-DIP edge must
					// keep the exact rail surface rather than replay the white content face.
					for _, edge := range []string{"top", "bottom"} {
						for inset := float32(3); inset < 16; inset += 3 {
							y := viewport.Y + inset*zoom
							if edge == "bottom" {
								y = viewport.Y + viewport.H - inset*zoom
							}
							got := img.RGBAAt(int(viewport.X+4*zoom), int(y))
							if got.R != p.Sidebar.R || got.G != p.Sidebar.G || got.B != p.Sidebar.B {
								t.Fatalf("%s %s edge has a contrasting band: pixel=%v want=%v state=%+v", stage, edge, got, p.Sidebar, a.navScroll)
							}
						}
					}
					if os.Getenv("PREVIEW_OUT") != "" && zoom == 1.3 {
						writeRGBA(t, img, os.Getenv("PREVIEW_OUT"), fmt.Sprintf("sidebar-%s-dark%v.png", stage, dark))
					}
				}
				check("top")
				tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 240)
				tt.Advance(time.Second)
				if a.navScroll.Y <= 0 || a.navScroll.Y >= a.navScroll.MaxY {
					t.Fatalf("expected middle of list: %+v", a.navScroll)
				}
				check("middle")
				tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 100000)
				tt.Advance(time.Second)
				if a.navScroll.Y < a.navScroll.MaxY-1 {
					t.Fatalf("did not reach end: %+v", a.navScroll)
				}
				check("bottom")
				tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, -100000)
				tt.Advance(time.Second)
				if a.navScroll.Y > 1 {
					t.Fatalf("did not return to top: %+v", a.navScroll)
				}
				check("returned-top")
				// Filtering a long tree down to one row must clear both overflow edges.
				a.filterQuery = "Request 00"
				tt.Frame()
				tt.Advance(time.Second)
				if a.navScroll.MaxY > 0 {
					t.Fatalf("filtered tree still overflows: %+v", a.navScroll)
				}
				check("filtered")
				if err := tt.Click(a.msg().Settings); err != nil {
					t.Fatal(err)
				}
				if !a.showSettings {
					t.Fatal("fixed settings action blocked after scrolling")
				}
			})
		}
	}
}
