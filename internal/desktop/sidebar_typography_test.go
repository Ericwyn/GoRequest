package desktop

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// Search highlights must not change the typeface, weight, or tracking of a
// name. Medium/bold at 13 DIP crowds the Latin glyphs of CJK UI typefaces.
func TestSidebarNameTypographyRegularAndHighlighted(t *testing.T) {
	a, _ := openTestProject(t, "Typography")
	p := uikit.PaletteFor(ui.LightTheme())
	const name = "chat_completions(go-to-openai) 中文请求"
	for _, size := range []int{11, 14, 18, 20} {
		a.mgr.cfg.cfg.InterfaceFontSize = size
		a.filterQuery = ""
		font := ui.Font{Family: "Noto Sans CJK SC", Size: float32(size), Weight: 400}
		plain := ui.ShapeRichText(a.nameSpans(p, name, p.Text), font, 0)
		for _, query := range []string{"", "completions", "中文", "missing"} {
			a.filterQuery = query
			spans := a.nameSpans(p, name, p.Text)
			var joined strings.Builder
			for _, sp := range spans {
				joined.WriteString(sp.Text)
				if sp.Weight != 400 || sp.Font != "" || sp.LetterSpacing != 0 || sp.Features != "" {
					t.Fatalf("sidebar overrides regular inherited typography: %+v", sp)
				}
				want := float32(size) * 13 / uikit.DefaultUIFontSize()
				if sp.Size != want {
					t.Fatalf("font size %g want %g", sp.Size, want)
				}
			}
			if joined.String() != name {
				t.Fatal("highlight changed request name")
			}
			highlighted := ui.ShapeRichText(spans, font, 0)
			for index := 0; index <= len(utf16.Encode([]rune(name))); index++ {
				if highlighted.Caret(index) != plain.Caret(index) {
					t.Fatalf("highlight changes glyph positions: query=%q index=%d size=%d", query, index, size)
				}
			}
		}
	}
}

// Exercise the actual request-row renderer with the reported font. It must
// match an ordinary regular-weight label, including while selected. This
// catches reintroducing 500/600 on the row even if nameSpans stays regular.
func TestSidebarLatinMatchesRegularNativeText(t *testing.T) {
	a, ps := openTestProject(t, "Latin typography")
	family := installedFontCatalog().resolve("Noto Sans CJK SC", "")
	if family == "" {
		family = installedTestFont(t, false)
	}
	a.mgr.cfg.cfg.InterfaceFont = family
	e, err := ps.project.NewRequest("", "chat_completions(go-to-openai) 中文请求")
	if err != nil {
		t.Fatal(err)
	}
	e.Request.HTTP.Method = "POST"
	for _, dark := range []bool{false, true} {
		appearance := "Light"
		if dark {
			appearance = "Dark"
		}
		a.mgr.cfg.cfg.Appearance = appearance
		for _, size := range []int{11, 14, 18} {
			a.mgr.cfg.cfg.InterfaceFontSize = size
			for _, zoom := range []float32{1, 1.3, 2} {
				a.mgr.cfg.cfg.InterfaceScale = zoom
				for _, selected := range []bool{false, true} {
					ps.sel = ""
					ps.requestSelection = make(map[string]bool)
					if selected {
						ps.sel = "req:" + e.Request.ID
						ps.requestSelection["req:"+e.Request.ID] = true
					}
					render := func(reference bool) *ui.Tester {
						tt := ui.NewTester(func(c *ui.Context) {
							applyAppearance(c, a.mgr.cfg)
							c.SetZoom(a.mgr.cfg.interfaceScale())
							p := uikit.PaletteFor(c.Theme())
							ui.Column(c).Fill().Padding(16).Background(p.Sidebar).Children(func() {
								if !reference {
									a.requestRow(c, c.Theme(), ps, e, 0, 0)
									return
								}
								row := ui.Row(c).FillWidth().AlignItems(ui.Center).Height(30).Padding(0, 8).Clip()
								if selected {
									row.Background(p.Selection)
								}
								row.Children(func() {
									ui.Text(c, "POST").Font("monospace").FontWeight(700).FontSize(11).TextColor(uikit.MethodColor("POST", p)).Width(treeMethodWidth).Shrink(0).SingleLine()
									ui.Text(c, e.Request.Name).FontWeight(400).FontSize(uikit.UIFontSize(c, 13)).TextColor(p.Text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
								})
							})
						}, 1100, 160)
						tt.Advance(time.Second)
						return tt
					}
					actual, expected := render(false), render(true)
					if !bytes.Equal(actual.Image().Pix, expected.Image().Pix) {
						t.Fatalf("request text differs from native regular label: dark=%v font=%s size=%d zoom=%g selected=%v", dark, family, size, zoom, selected)
					}
				}
			}
		}
	}
}

func TestSidebarTypographyNativePreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT to export native renders")
	}
	a, ps := openTestProject(t, "Typography")
	family := installedFontCatalog().resolve("Noto Sans CJK SC", "")
	if family == "" {
		t.Skip("Noto Sans CJK SC not installed")
	}
	a.mgr.cfg.cfg.InterfaceFont = family
	folder, err := ps.project.NewFolder("", "cider-ai")
	if err != nil {
		t.Fatal(err)
	}
	ps.expanded[folder.RelPath] = true
	var entries []*core.RequestEntry
	for _, name := range []string{"anthropic-message", "chat_completions", "chat_completions(go-to-openai)", "chat_completions(openai)", "cider_ai_gpt_chat", "中文请求 English 混排"} {
		e, err := ps.project.NewRequest(folder.RelPath, name)
		if err != nil {
			t.Fatal(err)
		}
		e.Request.HTTP.Method = "POST"
		entries = append(entries, e)
	}
	folder = ps.project.Collections[0] // NewRequest rebuilds the immutable collection snapshot.
	for _, dark := range []bool{false, true} {
		a.mgr.cfg.cfg.Appearance = "Light"
		if dark {
			a.mgr.cfg.cfg.Appearance = "Dark"
		}
		for _, zoom := range []float32{1, 1.3, 2} {
			a.mgr.cfg.cfg.InterfaceScale = zoom
			ps.sel = ""
			ps.requestSelection = map[string]bool{}
			tt := ui.NewTester(func(c *ui.Context) {
				applyAppearance(c, a.mgr.cfg)
				c.SetZoom(a.mgr.cfg.interfaceScale())
				p := uikit.PaletteFor(c.Theme())
				ui.Column(c).Fill().Background(p.Sidebar).Padding(8).Children(func() {
					a.folderNode(c, c.Theme(), ps, folder, 0, 0)
				})
			}, int(360*zoom), int(280*zoom))
			tt.Advance(time.Second)
			writeRGBA(t, tt.Image(), out, fmt.Sprintf("sidebar-dark%v-zoom%g.png", dark, zoom))
			if err := tt.Click(entries[1].Request.Name); err != nil {
				t.Fatal(err)
			}
			tt.Move(1000, 1000)
			tt.Advance(time.Second)
			writeRGBA(t, tt.Image(), out, fmt.Sprintf("sidebar-selected-dark%v-zoom%g.png", dark, zoom))
		}
	}
}
