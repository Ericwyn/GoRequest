// Command brand-icons renders assets/brand/goto-logo.svg into every raster
// icon the app and its packages use. The SVG is the source of truth; this
// program mirrors its geometry exactly (one rounded square with a vertical
// gradient and a 2-unit border, two round-capped chevrons sharing one linear
// gradient) so the icons can be rebuilt on any OS without a browser, librsvg
// or macOS sips/iconutil, and with no dependency beyond the standard library. Keep the constants below in sync with the SVG.
//
//	go run ./scripts/brand-icons
//
// Outputs (all committed): assets/brand/goto-logo.png (1600 px, package
// icon), internal/brand/goto-logo.png (embedded copy), assets/brand/goto-512.png
// (Linux hicolor icon), internal/brand/goto-macos.png (1024 px with macOS
// optical margins, Dock icon) and assets/brand/goto.icns (macOS bundle).
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

const viewBox = 256

// macOS app icons keep transparent optical margins: the full 256-unit artwork
// is drawn at 900/1024 of the canvas, so the 232-unit rounded square fills
// about 80% of it like neighbouring Dock icons.
const macArtwork = 900.0 / 1024.0

type stop struct {
	at      float64
	r, g, b float64
}

type linear struct {
	x1, y1, x2, y2 float64
	stops          []stop
	opacity        float64
}

var (
	bgGrad   = linear{128, 12, 128, 244, []stop{{0, 0xFF, 0xFF, 0xFF}, {1, 0xF2, 0xF3, 0xF5}}, 1}
	gotoGrad = linear{56, 180, 196, 76, []stop{{0, 0xE8, 0x38, 0x1A}, {0.5, 0xF6, 0x5B, 0x1C}, {1, 0xFF, 0x95, 0x1A}}, 1}
	border   = linear{0, 0, 1, 0, []stop{{0, 0xE5, 0xE7, 0xEB}, {1, 0xE5, 0xE7, 0xEB}}, 1}
)

// paint is an image.Image whose colour at a device pixel is the gradient
// evaluated at that pixel's centre in SVG user space.
type paint struct {
	g             linear
	scale, offset float64
	bounds        image.Rectangle
}

func (p paint) ColorModel() color.Model { return color.RGBAModel }
func (p paint) Bounds() image.Rectangle { return p.bounds }
func (p paint) At(x, y int) color.Color {
	ux := (float64(x) + 0.5 - p.offset) / p.scale
	uy := (float64(y) + 0.5 - p.offset) / p.scale
	dx, dy := p.g.x2-p.g.x1, p.g.y2-p.g.y1
	t := ((ux-p.g.x1)*dx + (uy-p.g.y1)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	s := p.g.stops
	r, g, b := s[len(s)-1].r, s[len(s)-1].g, s[len(s)-1].b
	for i := 1; i < len(s); i++ {
		if t <= s[i].at {
			f := (t - s[i-1].at) / (s[i].at - s[i-1].at)
			r = s[i-1].r + (s[i].r-s[i-1].r)*f
			g = s[i-1].g + (s[i].g-s[i-1].g)*f
			b = s[i-1].b + (s[i].b-s[i-1].b)*f
			break
		}
	}
	a := p.g.opacity
	return color.RGBA{uint8(r*a + 0.5), uint8(g*a + 0.5), uint8(b*a + 0.5), uint8(255*a + 0.5)}
}

// Shapes are rendered with signed distance fields: every shape in the logo is
// a rounded rectangle or a round-capped polyline, whose exact distance is
// cheap to evaluate. Coverage is the distance clamped to one device pixel,
// which anti-aliases edges without any rasterizer dependency.
type shape func(x, y float64) float64 // signed distance in user units, <0 inside

func roundRect(x, y, w, h, r float64) shape {
	cx, cy, hx, hy := x+w/2, y+h/2, w/2-r, h/2-r
	return func(px, py float64) float64 {
		qx, qy := math.Abs(px-cx)-hx, math.Abs(py-cy)-hy
		return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
	}
}

func segment(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := math.Max(0, math.Min(1, ((px-ax)*dx+(py-ay)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(px-ax-t*dx, py-ay-t*dy)
}

// polyline is a stroke with round caps and joins: the union of its segments'
// capsules, so a translucent stroke is not darkened where segments meet.
func polyline(width float64, pts ...[2]float64) shape {
	return func(px, py float64) float64 {
		d := math.Inf(1)
		for i := 1; i < len(pts); i++ {
			d = math.Min(d, segment(px, py, pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1]))
		}
		return d - width/2
	}
}

type layer struct {
	s shape
	g linear
}

// render draws the logo on a transparent size×size canvas, the 256-unit
// artwork scaled to artwork×size and centred, compositing layers with
// source-over in premultiplied colour.
func render(size int, artwork float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scale := float64(size) * artwork / viewBox
	offset := (float64(size) - viewBox*scale) / 2
	sub := gotoGrad
	sub.opacity = 0.45
	layers := []layer{
		// rect x=12 y=12 w=h=232 rx=54; its 2-unit stroke is centred on the edge.
		{roundRect(11, 11, 234, 234, 55), border},
		{roundRect(13, 13, 230, 230, 53), bgGrad},
		{polyline(20, [2]float64{66, 82}, [2]float64{112, 128}, [2]float64{66, 174}), sub},
		{polyline(22, [2]float64{126, 70}, [2]float64{184, 128}, [2]float64{126, 186}), gotoGrad},
	}
	b := img.Bounds()
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			ux := (float64(x) + 0.5 - offset) / scale
			uy := (float64(y) + 0.5 - offset) / scale
			var r, g, bl, a float64
			for _, l := range layers {
				cov := math.Max(0, math.Min(1, 0.5-l.s(ux, uy)*scale))
				if cov == 0 {
					continue
				}
				c := paint{l.g, scale, offset, b}.At(x, y).(color.RGBA)
				k := cov / 255
				sr, sg, sb, sa := float64(c.R)*k, float64(c.G)*k, float64(c.B)*k, float64(c.A)*k
				r, g, bl, a = sr+r*(1-sa), sg+g*(1-sa), sb+bl*(1-sa), sa+a*(1-sa)
			}
			img.SetRGBA(x, y, color.RGBA{uint8(r*255 + 0.5), uint8(g*255 + 0.5), uint8(bl*255 + 0.5), uint8(a*255 + 0.5)})
		}
	}
	return img
}

func encode(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

func write(root, rel string, data []byte) {
	p := filepath.Join(root, rel)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s", rel)
}

// icns packs PNG payloads under their OSType codes; macOS 10.7+ reads PNG
// data for every one of these entries.
func icns() []byte {
	entries := []struct {
		kind string
		px   int
	}{
		{"icp4", 16}, {"icp5", 32}, {"ic11", 32}, {"ic12", 64}, {"ic07", 128},
		{"ic13", 256}, {"ic08", 256}, {"ic14", 512}, {"ic09", 512}, {"ic10", 1024},
	}
	var body bytes.Buffer
	for _, e := range entries {
		data := encode(render(e.px, macArtwork))
		body.WriteString(e.kind)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(data)))
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	logo := encode(render(1600, 1))
	write(root, "assets/brand/goto-logo.png", logo)
	write(root, "internal/brand/goto-logo.png", logo)
	write(root, "assets/brand/goto-512.png", encode(render(512, 1)))
	write(root, "internal/brand/goto-macos.png", encode(render(1024, macArtwork)))
	write(root, "assets/brand/goto.icns", icns())
}
