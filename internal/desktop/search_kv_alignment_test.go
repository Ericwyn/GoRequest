package desktop

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/egoist/mygo/ui"
)

func TestSidebarSearchSingleFocusOutline(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, size := range []int{14, 20} {
			for _, zoom := range []float32{1, 1.3, 2} {
				a, tab := headerLayoutFixture(t)
				a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
				a.mgr.cfg.cfg.Appearance = "Light"
				if dark {
					a.mgr.cfg.cfg.Appearance = "Dark"
				}
				a.mgr.cfg.cfg.InterfaceFontSize = size
				a.mgr.cfg.cfg.InterfaceScale = zoom
				a.filterFocus = true
				tt := ui.NewTester(a.View, 1600, 1200)
				tt.Advance(time.Second)
				outer, ok := tt.Find("sidebar-search")
				input, found := tt.Find("sidebar-search-input")
				caret, active := tt.TextCaret()
				if !ok || !found || !active {
					t.Fatal("search field missing/not focused")
				}
				if input.X <= outer.X || input.Y <= outer.Y || input.X+input.W > outer.X+outer.W || caret.Y < outer.Y || caret.Y+caret.H > outer.Y+outer.H {
					t.Fatalf("input escapes search container: outer=%+v input=%+v caret=%+v", outer, input, caret)
				}
				// The inner input's corners must be the same surface as its surrounding
				// field, not the old red rounded outline starting after the search icon.
				image := tt.Image()
				p := uikit.PaletteFor(func() *ui.Theme { th := ui.LightTheme(); th.Dark = dark; return th }())
				for _, x := range []float32{input.X + 2*zoom, input.X + input.W - 2*zoom} {
					pixel := image.RGBAAt(int(x), int(outer.Y+2*zoom))
					if pixel.R != p.Sidebar.R || pixel.G != p.Sidebar.G || pixel.B != p.Sidebar.B {
						t.Fatalf("inner search outline/background remains: pixel=%v surface=%v", pixel, p.Sidebar)
					}
				}
				tt.Type("Create")
				if a.filterQuery != "Create" || !tt.HasText(tab.Title) {
					t.Fatal("search stopped filtering")
				}
				tt.Key(0, ui.KeyEscape)
				if a.filterQuery != "" {
					t.Fatal("Escape did not clear")
				}
				if out := os.Getenv("PREVIEW_OUT"); out != "" && size == 14 {
					writeRGBA(t, tt.Image(), out, fmt.Sprintf("search-kv-dark%v-zoom%g.png", dark, zoom))
				}
			}
		}
	}
}

func TestKVCheckboxAndHeadingsAlign(t *testing.T) {
	for _, zoom := range []float32{1, 1.3, 2} {
		a, tab := headerLayoutFixture(t)
		a.mgr.cfg.cfg.InterfaceScale = zoom
		tt := ui.NewTester(a.View, 1600, 1400)
		tt.Advance(time.Second)
		master, ok := tt.Find("auto-headers-enable")
		if !ok {
			t.Fatal("master checkbox missing")
		}
		for _, row := range tab.HeaderRows {
			checkbox, ok := tt.Find("kv-enable:" + row.ID)
			if !ok || math.Abs(float64(checkbox.X-master.X)) > .1 {
				t.Fatalf("checkbox column differs: master=%+v row=%+v", master, checkbox)
			}
			key, _ := tt.Find("kv-key:" + row.ID)
			heading, _ := tt.Find(a.msg().Key)
			value, _ := tt.Find("kv-value:" + row.ID)
			valueHeading, _ := tt.Find(a.msg().Value)
			if math.Abs(float64(key.X-heading.X)) > .1 || math.Abs(float64(value.X-valueHeading.X)) > .1 {
				t.Fatalf("headings misaligned: key=%+v label=%+v value=%+v label=%+v", key, heading, value, valueHeading)
			}
			if !row.isBlank() {
				drag, ok := tt.Find("kv-drag:" + row.ID)
				if !ok || drag.X < value.X+value.W {
					t.Fatal("drag handle must sit after value")
				}
			}
		}
	}
}
