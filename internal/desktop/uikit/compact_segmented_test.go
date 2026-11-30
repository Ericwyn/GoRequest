package uikit

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCompactSegmentedGeometryPointerAndKeyboard(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, zoom := range []float32{1, 1.5, 2} {
			p := lightPalette
			if dark {
				p = darkPalette
			}
			selected, changes := 0, 0
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetZoom(zoom)
				c.SetTheme(Theme(p, dark))
				ui.Column(c).Padding(12).AlignItems(ui.Start).Children(func() {
					if CompactSegmented(c, p, &selected, "Inline", "Project File", "Local Mapping").Label("source").Changed() {
						changes++
					}
				})
			}, 800, 300)
			r, ok := tt.Find("source")
			if !ok || math.Abs(float64(r.H-28*zoom)) > .5 {
				t.Fatalf("control height: %+v", r)
			}
			if err := tt.Click("Project File"); err != nil {
				t.Fatal(err)
			}
			if selected != 1 || changes != 1 {
				t.Fatalf("click selection=%d changes=%d", selected, changes)
			}
			tt.Key(0, ui.KeyRight)
			if selected != 2 {
				t.Fatal("radio arrow navigation lost")
			}
			tt.Key(0, ui.KeyHome)
			if selected != 0 {
				t.Fatal("radio Home navigation lost")
			}
			item, _ := tt.Find("Local Mapping")
			tt.Move(item.X+item.W/2, item.Y+item.H/2)
			if tt.Cursor() != ui.CursorPointer {
				t.Fatal("segment lacks pointer cursor")
			}
			tt.Advance(time.Second)
			tt.Frame()
			if tt.FramePending() {
				t.Fatal("compact switch keeps animating at rest")
			}
		}
	}
}

func TestCompactSegmentedDisabled(t *testing.T) {
	selected := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(12).Disabled(true).Children(func() { CompactSegmented(c, lightPalette, &selected, "One", "Two") })
	}, 300, 100)
	r, _ := tt.Find("Two")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	if tt.Cursor() == ui.CursorPointer {
		t.Fatal("disabled segment advertises action cursor")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Key(0, ui.KeyRight)
	if selected != 0 {
		t.Fatal("disabled segment accepted input")
	}
}
