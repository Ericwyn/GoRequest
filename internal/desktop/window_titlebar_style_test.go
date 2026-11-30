package desktop

import (
	"fmt"
	"image/color"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Check actual pixels rather than just the token values: all three controls
// share the reference's neutral circles, including hover/pressed states.
func TestTitleBarGNOMEStyleSurfaces(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, zoom := range []float32{1, 2} {
			t.Run(fmt.Sprintf("dark%v/zoom%g", dark, zoom), func(t *testing.T) {
				w := &titleBarTestWindow{}
				m := messagesFor(langEnglish)
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					ui.Column(c).Fill().Children(func() {
						renderWindowTitleBar(c, w, "GoRequest", m)
					})
				}, 720, 100)
				tt.SetDark(dark)
				background, button, hover, pressed := "#eeeef0", "#dedee2", "#d2d2d7", "#c6c6cc"
				if dark {
					background, button, hover, pressed = "#242424", "#3c3c3c", "#4b4b4b", "#565656"
				}
				assertPixel := func(x, y float32, hex string) {
					t.Helper()
					c := ui.Hex(hex)
					want := color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
					if got := tt.Image().RGBAAt(int(x), int(y)); got != want {
						t.Fatalf("pixel (%g,%g)=%v, want %v (%s)", x, y, got, want, hex)
					}
				}
				assertPixel(360, 4, background)
				separator := "#dcdce1"
				if dark {
					separator = "#343437"
				}
				assertPixel(360, 39, separator)
				for _, label := range []string{m.WindowMinimize, m.WindowMaximize, m.WindowClose} {
					r, ok := tt.Find(label)
					if !ok {
						t.Fatalf("missing %s", label)
					}
					x, y := r.X+4, r.Y+r.H/2 // circle fill, clear of the glyph
					assertPixel(x, y, button)
					tt.Move(r.X+r.W/2, y)
					assertPixel(x, y, hover)
					tt.Press(r.X+r.W/2, y)
					assertPixel(x, y, pressed)
					tt.Release(360, 60) // don't invoke Close while checking visuals
					tt.Move(360, 60)
					assertPixel(x, y, button)
				}
				writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("gnome-titlebar-dark%v-%gx.png", dark, zoom))
			})
		}
	}
}

// A title bar must be evaluated against both workbench surfaces, especially
// the empty state where a white header used to merge with the content pane.
func TestTitleBarWorkbenchSurfaceHierarchy(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := setupPreviewProject(t, dark)
		a.separateTitleBar = true
		a.win = &titleBarTestWindow{}
		a.ps.tabs = nil
		a.ps.active = 0
		for _, zoom := range []float32{1, 2} {
			a.mgr.cfg.cfg.InterfaceScale = zoom
			img := ui.Render(a.View, 1440, 1000, 1)
			header := img.RGBAAt(720, 4)
			sidebar := img.RGBAAt(250, 500)
			content := img.RGBAAt(1000, 500)
			if header == sidebar || header == content {
				t.Fatalf("header merges with workbench: dark=%v zoom=%g header=%v sidebar=%v content=%v", dark, zoom, header, sidebar, content)
			}
			if !dark && !(header.R < sidebar.R && sidebar.R < content.R) {
				t.Fatalf("want light gray header, lighter sidebar, white content: %v / %v / %v", header, sidebar, content)
			}
			writeRGBA(t, img, os.Getenv("PREVIEW_OUT"), fmt.Sprintf("titlebar-empty-dark%v-%gx.png", dark, zoom))
		}
	}
}
