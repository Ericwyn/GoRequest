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
				background, button, hover, pressed := "#ffffff", "#ebebeb", "#dedede", "#cecece"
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
