package desktop

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWorkbenchHeaderSeparatorsAlign(t *testing.T) {
	a, ps := openTestProject(t, "Aligned headers")
	tab := openRequestTabs(t, ps, "chat_completions")[0]
	for _, dark := range []bool{false, true} {
		a.mgr.cfg.cfg.Appearance = "Light"
		if dark {
			a.mgr.cfg.cfg.Appearance = "Dark"
		}
		for _, separate := range []bool{false, true} {
			a.separateTitleBar = separate
			for _, size := range []int{14, 20} {
				a.mgr.cfg.cfg.InterfaceFontSize = size
				for _, zoom := range interfaceScales {
					a.mgr.cfg.cfg.InterfaceScale = zoom
					for _, band := range []float32{0, 28, 38} {
						tt := ui.NewTester(a.View, 1600, 1000)
						tt.SetTitleBar(ui.TitleBar{Height: band, Left: 78})
						tt.Advance(time.Second)
						line, ok := tt.Find("sidebar-header-separator")
						header, found := tt.Find("workspace-header")
						if !ok || !found {
							t.Fatal("header geometry missing")
						}
						// Sidebar paints a separate 1 DIP rule; the workspace paints the same
						// rule as its bottom border, so compare their top and bottom edges.
						if math.Abs(float64(line.Y+line.H-header.Y-header.H)) > .1 {
							t.Fatalf("header separators differ: sidebar=%+v workspace=%+v zoom=%g size=%d band=%g separate=%v", line, header, zoom, size, band, separate)
						}
						requestTab, found := tt.Find(tabDisplayLabel(tab))
						if !found || requestTab.Y < header.Y+header.H-.1 {
							t.Fatal("tab overlaps header separator")
						}
						project, found := tt.Find(ps.name())
						if !found || project.Y < header.Y || project.Y+project.H > header.Y+header.H {
							t.Fatal("header controls escape toolbar")
						}
						if math.Abs(float64(project.Y+project.H/2-(header.Y+(header.H-zoom)/2))) > float64(zoom) {
							t.Fatal("toolbar controls not centered above separator")
						}
					}
				}
			}
		}
	}
}

func TestWorkbenchHeaderAlignmentPreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT for native renders")
	}
	for _, dark := range []bool{false, true} {
		for _, zoom := range []float32{1, 1.3, 2} {
			a := setupPreviewProject(t, dark)
			a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
			a.mgr.cfg.cfg.InterfaceScale = zoom
			a.separateTitleBar = true
			tt := ui.NewTester(a.View, int(1250*zoom), int(780*zoom))
			tt.Advance(time.Second)
			writeRGBA(t, tt.Image(), out, fmt.Sprintf("header-alignment-dark%v-zoom%g.png", dark, zoom))
		}
	}
}
