package uikit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestScrollEdgesKeepSurfaceAndPassThrough(t *testing.T) {
	for _, p := range []Palette{lightPalette, darkPalette} {
		for _, state := range []ui.ScrollState{{}, {Y: 0, MaxY: 100}, {Y: 40, MaxY: 100}, {Y: 100, MaxY: 100}} {
			clicks := 0
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Fill().Background(p.Sidebar).Children(func() {
					b := ui.ButtonBase(c).Fill().Label("under-edge")
					if b.Clicked() {
						clicks++
					}
					ScrollEdges(c, p, &state)
				})
			}, 200, 120)
			tt.Advance(time.Second)
			for _, label := range []string{"scroll-edge-top", "scroll-edge-bottom"} {
				r, ok := tt.Find(label)
				if !ok || r.H != 1 || r.W != 200 {
					t.Fatalf("edge should be a single overlay hairline: %s %+v", label, r)
				}
			}
			img := tt.Image()
			for _, y := range []int{3, 8, 16, 104, 111, 116} {
				got := img.RGBAAt(4, y)
				if got.R != p.Sidebar.R || got.G != p.Sidebar.G || got.B != p.Sidebar.B {
					t.Fatalf("edge changed rail face: %v want %v", got, p.Sidebar)
				}
			}
			top, bottom := img.RGBAAt(4, 0), img.RGBAAt(4, 119)
			isFace := func(r, g, b uint8) bool { return r == p.Sidebar.R && g == p.Sidebar.G && b == p.Sidebar.B }
			if isFace(top.R, top.G, top.B) != (state.Y <= 1) {
				t.Fatalf("top overflow indicator out of sync: %+v pixel=%v", state, top)
			}
			if isFace(bottom.R, bottom.G, bottom.B) != (state.Y >= state.MaxY-1) {
				t.Fatalf("bottom overflow indicator out of sync: %+v pixel=%v", state, bottom)
			}
			tt.ClickAt(100, 0)
			tt.ClickAt(100, 119)
			if clicks != 2 {
				t.Fatal("scroll edges intercepted underlying input")
			}
			tt.Frame()
			if tt.FramePending() {
				t.Fatal("idle edges keep asking for frames")
			}
		}
	}
}
