package desktop

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestGoToAboutShowsCurrentAndOriginalProjectsAndOfflineLicense(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/dark%t", lang, dark), func(t *testing.T) {
				m, _ := newTestManager(t)
				m.cfg.cfg.Language = string(lang)
				m.cfg.path = ""
				if dark {
					m.cfg.cfg.Appearance = "Dark"
				}
				open := true
				tt := ui.NewTester(func(c *ui.Context) {
					applyAppearance(c, m.cfg)
					renderSettings(c, c.Theme(), m.cfg, m.workspacePrefs(), &open, func(string) {})
				}, 1200, 900)
				if err := tt.Click(settingsCategoryTitles(lang)[settingsCategoryAbout]); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				at := aboutTextsFor(lang)
				for _, text := range []string{aboutProjectURL, "GoRequest · Flyinsky2004", at.Attribution, at.Warranty} {
					if !tt.HasText(text) {
						t.Fatalf("About missing %s", text)
					}
				}
				if out := os.Getenv("PREVIEW_OUT"); out != "" {
					writeRGBA(t, tt.Image(), out, fmt.Sprintf("goto-about-%s-dark%t.png", lang, dark))
				}
				viewport, _ := tt.Find("settings-content-scroll")
				found := false
				for i := 0; i < 25; i++ {
					r, ok := tt.Find(at.License)
					if ok && r.H > 0 && r.Y >= viewport.Y && r.Y+r.H <= viewport.Y+viewport.H {
						if err := tt.Click(at.License); err != nil {
							t.Fatal(err)
						}
						tt.Advance(time.Second)
						found = true
						break
					}
					tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 50)
					tt.Advance(time.Second)
				}
				if !found || !tt.HasText("GNU AFFERO GENERAL PUBLIC LICENSE") {
					t.Fatal("full offline license not available")
				}
				if err := tt.Click(messagesFor(lang).Done); err != nil {
					t.Fatal(err)
				}
				if open {
					t.Fatal("license content obscured Done")
				}
			})
		}
	}
}

func TestGoToSourceRevisionLinkIsExactWhenInjected(t *testing.T) {
	before := buildSourceRevision
	t.Cleanup(func() { buildSourceRevision = before })
	buildSourceRevision = "0123456789abcdef0123456789abcdef01234567"
	if correspondingSourceURL() != aboutProjectURL+"/tree/"+buildSourceRevision {
		t.Fatal("packaged source link lost revision")
	}
	for _, rev := range []string{"", "../main", "invalid", "0123456789abcdef0123456789abcdef0123456g"} {
		if validSourceRevision(rev) {
			t.Fatalf("invalid source revision accepted: %q", rev)
		}
	}
}
