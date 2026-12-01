package uikit

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStandardControlsShareGeometryAndSemantics(t *testing.T) {
	for _, size := range []float32{11, 14, 20} {
		for _, zoom := range []float32{1, 1.5, 2} {
			value := "editable"
			selected := 0
			clicks := 0
			tt := ui.NewTester(func(c *ui.Context) {
				th := Theme(lightPalette, false)
				th.FontSize = size
				c.SetTheme(th)
				c.SetZoom(zoom)
				ui.Column(c).Padding(12).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if Button(c, "Secondary").Label("secondary").Clicked() {
							clicks++
						}
						PrimaryButton(c, "Primary").Label("primary")
						TextInput(c, &value).Width(160).Label("input")
						e, _ := FormSegmented(c, lightPalette, &selected, []string{"A", "B"})
						e.Label("form-segments")
					})
					CompactSegmented(c, lightPalette, &selected, "Compact A", "Compact B").Label("compact")
				})
			}, 1600, 500)
			var expected, centerY float32
			for _, key := range []string{"secondary", "primary", "input", "form-segments"} {
				r, ok := tt.Find(key)
				if !ok || r.H <= 0 {
					t.Fatalf("missing %s", key)
				}
				if expected == 0 {
					expected = r.H
					centerY = r.Y + r.H/2
				}
				if math.Abs(float64(centerY-r.Y-r.H/2)) > .5 {
					t.Fatalf("unaligned control center: %s %+v expected %g", key, r, centerY)
				}
				if math.Abs(float64(expected-r.H)) > .5 {
					t.Fatalf("font=%g zoom=%g unaligned %s %+v expected %g", size, zoom, key, r, expected)
				}
			}
			if err := tt.Click("secondary"); err != nil || clicks != 1 {
				t.Fatalf("button behavior %v %d", err, clicks)
			}
			tt.Click("B")
			if selected != 1 {
				t.Fatal("form segment did not select")
			}
			tt.Key(0, ui.KeyHome)
			if selected != 0 {
				t.Fatal("segment keyboard contract lost")
			}
			r, _ := tt.Find("compact")
			if math.Abs(float64(r.H-HeightCompact*zoom)) > .5 {
				t.Fatal("inspector compact height regressed")
			}
		}
	}
}
func TestModalShellBoundsDismissalAndContentBudget(t *testing.T) {
	for _, size := range [][2]int{{1200, 900}, {640, 480}, {360, 280}} {
		for _, zoom := range []float32{1, 2} {
			open := true
			dismissed := false
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetZoom(zoom)
				c.SetTheme(Theme(lightPalette, false))
				shell := Modal(c, &open, func() {
					DialogContent(c, 860, 700).Label("content").Children(func() {
						DialogTitle(c, "Tool title")
						ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
							for i := 0; i < 20; i++ {
								ui.Text(c, "scrollable row")
							}
						})
						Button(c, "Close").Label("close")
					})
				})
				shell.Label("shell")
				if shell.Dismissed() {
					dismissed = true
				}
			}, size[0], size[1])
			r, ok := tt.Find("shell")
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+.5 || r.Y+r.H > float32(size[1])+.5 {
				t.Fatalf("shell outside %v zoom=%g: %+v", size, zoom, r)
			}
			tt.Key(0, ui.KeyEscape)
			if open || !dismissed {
				t.Fatal("escape/dismissed changed")
			}
		}
	}
}

func TestStandardMethodTagsNeverEllipsize(t *testing.T) {
	for _, method := range []string{"GET", "POST", "DELETE", "OPTIONS", "HEAD", "PATCH"} {
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(Theme(lightPalette, false))
			TabItem(c, lightPalette, method, TabSpec{Method: method, Title: "Long request title", Active: true}, "close")
		}, 300, 80)
		r, ok := tt.Find(method)
		w, _ := ui.ShapeText(method, ui.Font{Family: "monospace", Size: 11, Weight: 700}, 0).Size()
		if !ok || r.W < w {
			t.Fatalf("method %s cut: %+v measured %g", method, r, w)
		}
	}
}
