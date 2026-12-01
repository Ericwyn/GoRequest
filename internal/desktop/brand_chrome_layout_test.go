package desktop

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"runtime"
	"testing"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
	"github.com/egoist/mygo/ui"
)

// The bars are injected native API fixtures, not measurements of a live Mac.
// Include full screen, a usual compact band, and taller AppKit bands.
func TestBrandChromeGeometry(t *testing.T) {
	for _, width := range []int{220, 280, 380} {
		for _, band := range []float32{0, 22, 28, 38} {
			for _, zoom := range []float32{0.8, 1, 1.5} {
				for _, dark := range []bool{false, true} {
					t.Run(fmt.Sprintf("w%d/band%g/zoom%g/dark%v", width, band, zoom, dark), func(t *testing.T) {
						a := &App{}
						tt := ui.NewTester(func(c *ui.Context) {
							ui.Column(c).Width(float32(width)).Children(func() {
								a.navHeader(c, uikit.PaletteFor(c.Theme()))
								ui.Box(c).Height(1).FillWidth().Label("brand separator")
							})
						}, int(math.Ceil(float64(float32(width)*zoom))), 180)
						tt.SetTitleBar(ui.TitleBar{Height: band, Left: 70})
						tt.SetZoom(zoom)
						tt.SetScale(2)
						tt.SetDark(dark)
						tt.SetLocale("zh-CN")
						r, ok := tt.Find("GoTo")
						if !ok {
							t.Fatal("missing wordmark")
						}
						line, ok := tt.Find("brand separator")
						if !ok {
							t.Fatal("missing separator")
						}
						safe := float32(0)
						if runtime.GOOS == "darwin" {
							safe = band
						}
						above, below := r.Y-safe, line.Y-r.Y-r.H
						if above < 2*zoom || below < 2*zoom {
							t.Fatalf("wordmark overlaps/presses safe band or separator: text=%+v line=%+v safe=%g gaps=%g/%g", r, line, safe, above, below)
						}
						if runtime.GOOS == "darwin" && float32(math.Abs(float64(above-below))) > 1.1*zoom {
							t.Fatalf("unbalanced wordmark: above=%g below=%g", above, below)
						}
						if r.X < 11*zoom || r.X+r.W > float32(width-12)*zoom+0.1 {
							t.Fatalf("wordmark outside sidebar: %+v width=%d zoom=%g", r, width, zoom)
						}
						// A compact band must not displace Requests/search below the old header.
						if (runtime.GOOS != "darwin" || band/zoom <= 22) && math.Abs(float64(line.Y-52*zoom)) > 0.1 {
							t.Fatalf("compact header moved downstream content: separator=%+v", line)
						}
						if width == 220 && band == 22 && zoom == 1 && !dark {
							shaped := ui.ShapeText("GoTo", ui.Font{Size: 17, Weight: 700}, r.W+1)
							t.Logf("text=%+v separatorY=%g safeBand=%g gaps=%g/%g shapedLines=%+v", r, line.Y, safe, above, below, shaped.Lines())
						}
					})
				}
			}
		}
	}
}

// Exercise the actual sidebar below the header, in both languages, without
// opening windows or touching the user's preferences.
func TestBrandChromeSidebarControls(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, width := range []float32{220, 380} {
			t.Run(fmt.Sprintf("%s/%g", lang, width), func(t *testing.T) {
				m, _ := newTestManager(t)
				m.cfg.cfg.Language = string(lang)
				if err := m.openProject(writeProject(t, "Brand chrome")); err != nil {
					t.Fatal(err)
				}
				a := m.workspaces[0]
				a.navWidth = width
				a.filterFocus = true
				tt := ui.NewTester(func(c *ui.Context) { a.nav(c, c.Theme()) }, int(width), 640)
				tt.SetTitleBar(ui.TitleBar{Height: 22, Left: 70})
				brand, _ := tt.Find("GoTo")
				requests, ok := tt.Find(a.msg().RequestsGroup)
				if !ok || requests.Y <= brand.Y+brand.H {
					t.Fatalf("Requests obscured: brand=%+v requests=%+v found=%v", brand, requests, ok)
				}
				tt.Type("中文")
				if a.filterQuery != "中文" {
					t.Fatalf("search input unavailable: %q", a.filterQuery)
				}
				if err := tt.Click(a.msg().Settings); err != nil {
					t.Fatal(err)
				}
				if !a.showSettings {
					t.Fatal("settings click unavailable")
				}
			})
		}
	}
}

// The rail header holds the logo, wordmark and Settings button on one row.
func TestBrandChromeHeaderSettings(t *testing.T) {
	for _, width := range []float32{220, 380} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m, _ := newTestManager(t)
			if err := m.openProject(writeProject(t, "Brand footer")); err != nil {
				t.Fatal(err)
			}
			a := m.workspaces[0]
			a.navWidth = width
			tt := ui.NewTester(func(c *ui.Context) { a.nav(c, c.Theme()) }, int(width), 640)
			tt.SetTitleBar(ui.TitleBar{Height: 22, Left: 70})
			logo, okLogo := tt.Find("sidebar-logo")
			word, okWord := tt.Find("GoTo")
			gear, okGear := tt.Find(a.msg().Settings)
			sep, okSep := tt.Find("sidebar-header-separator")
			if !okLogo || !okWord || !okGear || !okSep {
				t.Fatalf("header parts missing: logo=%v word=%v gear=%v sep=%v", okLogo, okWord, okGear, okSep)
			}
			if logo.X+logo.W > word.X || word.X+word.W > gear.X || gear.Y+gear.H > sep.Y {
				t.Fatalf("header order/fit wrong: logo=%+v word=%+v gear=%+v sep=%+v", logo, word, gear, sep)
			}
			if gear.X+gear.W > width || width-(gear.X+gear.W) > 12 {
				t.Fatalf("settings button not at the right edge: %+v width=%g", gear, width)
			}
			if _, ok := tt.Find("sidebar-version"); ok {
				t.Fatal("version footer should live in the status bar, not the sidebar")
			}
			if err := tt.Click(a.msg().Settings); err != nil || !a.showSettings {
				t.Fatalf("settings click: err=%v shown=%v", err, a.showSettings)
			}
			if dir := os.Getenv("GOTO_BRAND_SNAPSHOT"); dir != "" {
				f, err := os.Create(fmt.Sprintf("%s/nav-%g.png", dir, width))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestNavVersionLabel(t *testing.T) {
	for in, want := range map[string]string{"": "dev", "0.1.0": "v0.1.0", "v1.2.3": "v1.2.3", " dev ": "dev"} {
		if got := navVersionLabel(in); got != want {
			t.Errorf("navVersionLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

// The window's bottom status bar keeps the status message on the left and the
// clickable product version at its right end, even with no status message.
func TestStatusBarShowsVersionAtRightEnd(t *testing.T) {
	for _, status := range []string{"", "Opened Demo (0 requests)"} {
		a, _ := openTestProject(t, "StatusVersion")
		a.status = status
		tt := ui.NewTester(a.View, 1200, 700)
		tt.Frame()
		bar, okBar := tt.Find("status-bar")
		ver, okVer := tt.Find("status-version")
		if !okBar || !okVer {
			t.Fatalf("status bar or version missing (status=%q): %v %v", status, okBar, okVer)
		}
		if bar.Y+bar.H < 700-1 || 1200-(ver.X+ver.W) > 12 || ver.Y < bar.Y {
			t.Fatalf("version not at the status bar's right end: bar=%+v ver=%+v", bar, ver)
		}
		if !tt.HasText("GoTo API Client, dev") {
			t.Fatal("version text missing")
		}
		if status != "" {
			msg, ok := tt.Find(status)
			if !ok || msg.X > 20 {
				t.Fatalf("status message not at the left: %+v %v", msg, ok)
			}
		}
		if err := tt.Click("status-version"); err != nil {
			t.Fatal(err)
		}
		if got := tt.OpenedURLs(); len(got) != 1 || got[0] != aboutProjectURL {
			t.Fatalf("opened %v, want %s", got, aboutProjectURL)
		}
	}
}
