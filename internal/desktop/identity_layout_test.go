package desktop

import (
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func identityLayoutFixture(t *testing.T) *App {
	t.Helper()
	a, ps := openTestProject(t, "Identity layout")
	folder, err := ps.project.NewFolder("", "Users")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ps.project.NewRequest("users", "Current user"); err != nil {
		t.Fatal(err)
	}
	if _, err = ps.project.CreateAuthScheme(&core.AuthScheme{ID: "team-bearer", Type: "bearer", Token: "{{secret.apiToken}}"}); err != nil {
		t.Fatal(err)
	}
	st := identityMgmtFor(ps)
	st.folderRel = collectionRelOf(folder.RelPath)
	a.openIdentityManagement(nil, 0)
	return a
}

func TestIdentityLayoutGeometryAndPreviews(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, dark := range []bool{false, true} {
			for _, zoom := range []float32{1, 1.5, 2} {
				for _, size := range [][2]int{{1280, 900}, {1024, 640}, {800, 640}} {
					t.Run(fmt.Sprintf("%s/dark%v/%g/%v", lang, dark, zoom, size), func(t *testing.T) {
						a := identityLayoutFixture(t)
						a.mgr.cfg.cfg.Language = string(lang)
						a.mgr.cfg.cfg.InterfaceScale = zoom
						if dark {
							a.mgr.cfg.setAppearance("Dark")
						} else {
							a.mgr.cfg.setAppearance("Light")
						}
						st := identityMgmtFor(a.ps)
						var closeY float32
						for section := 0; section < 4; section++ {
							a.openIdentityManagement(nil, section)
							tt := ui.NewTester(a.View, size[0], size[1])
							close, ok := tt.Find("identity-close")
							if !ok || close.W <= 0 || close.Y < 0 || close.Y+close.H > float32(size[1]) {
								t.Fatalf("close inaccessible: %+v", close)
							}
							dialog, _ := tt.Find("identity-dialog")
							content, _ := tt.Find("identity-content")
							if dialog.X < -0.5 || dialog.X+dialog.W > float32(size[0])+.5 || content.H <= 0 {
								t.Fatalf("dialog overflow: %+v content=%+v", dialog, content)
							}
							if section == 0 {
								closeY = close.Y
							} else if math.Abs(float64(close.Y-closeY)) > .5 {
								t.Fatalf("header jumped: %g -> %g", closeY, close.Y)
							}
							if section == 0 || section == 1 {
								label := "identity-scheme-editor"
								if section == 1 {
									label = "identity-folder-editor"
								}
								card, _ := tt.Find(label)
								for tries := 0; card.W <= 0 && tries < 20; tries++ {
									tt.Scroll(content.X+content.W/2, content.Y+content.H/2, 0, 24)
									card, _ = tt.Find(label)
								}
								if card.W <= 0 || card.X < content.X || card.X+card.W > content.X+content.W+.5 {
									t.Fatalf("card not reachable: %+v in %+v", card, content)
								}
							}
							if section == 0 && zoom == 1 && size[0] == 1280 {
								m := a.identityManagementMsg()
								id, _ := tt.Find(m.SchemeID)
								typ, _ := tt.Find(m.SchemeType)
								token, _ := tt.Find(m.SchemeToken)
								save, _ := tt.Find(m.SchemeSave)
								if typ.Y-id.Y < 48 || token.Y-typ.Y < 48 || save.Y-token.Y < 48 {
									t.Fatalf("cramped fields: id=%+v type=%+v token=%+v save=%+v", id, typ, token, save)
								}
							}
							if lang == langSimplifiedChinese && ((size[0] == 1280 && zoom == 1) || (size[0] == 800 && zoom == 2)) {
								writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("identity-section%d-dark%v-%g-%d.png", section, dark, zoom, size[0]))
							}
							if err := tt.Click("identity-close"); err != nil || st.open {
								t.Fatalf("close failed: %v open=%v", err, st.open)
							}
						}
					})
				}
			}
		}
	}
}

func TestIdentityFolderLayoutSaveViaControls(t *testing.T) {
	a := identityLayoutFixture(t)
	st := identityMgmtFor(a.ps)
	a.openIdentityManagement(nil, 1)
	tt := ui.NewTester(a.View, 1280, 900)
	if err := tt.Click("identity-folder-mode"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if st.folderMode != "none" {
		t.Fatalf("mode=%s", st.folderMode)
	}
	if err := tt.Click(a.identityManagementMsg().FolderSave); err != nil {
		t.Fatal(err)
	}
	reopened, err := core.OpenProject(a.ps.root)
	if err != nil {
		t.Fatal(err)
	}
	if auth := reopened.FolderAuth(st.folderRel); auth == nil || auth.Mode != "none" {
		t.Fatalf("folder save not persisted: %+v", auth)
	}
}

func TestIdentityNavigationAndSmallWindowSaveReachable(t *testing.T) {
	a := identityLayoutFixture(t)
	st := identityMgmtFor(a.ps)
	tt := ui.NewTester(a.View, 1280, 900)
	m := a.identityManagementMsg()
	for section, label := range []string{m.SchemesSection, m.FolderSection, m.CredSection, m.DiagSection} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if st.section != section {
			t.Fatalf("navigation %q did not switch: %d", label, st.section)
		}
	}
	st.credValue = "temporary not persisted"
	if err := tt.Click("identity-close"); err != nil {
		t.Fatal(err)
	}
	if st.credValue != "" {
		t.Fatal("close retained credential draft")
	}
	// Small/high-zoom view: scroll until Save is actually hit-testable and
	// submit through the real control, rather than just locating its text.
	a.mgr.cfg.cfg.InterfaceScale = 2
	a.openIdentityManagement(nil, 1)
	tt = ui.NewTester(a.View, 800, 640)
	content, _ := tt.Find("identity-content")
	saved := false
	for tries := 0; tries < 30; tries++ {
		r, _ := tt.Find(m.FolderSave)
		if r.W > 0 && r.Y+r.H/2 > content.Y && r.Y+r.H/2 < content.Y+content.H {
			if err := tt.Click(m.FolderSave); err != nil {
				t.Fatal(err)
			}
			if st.notice != "" {
				saved = true
				break
			}
		}
		tt.Scroll(content.X+content.W/2, content.Y+content.H/2, 0, 16)
	}
	if !saved {
		t.Fatalf("Save unreachable: notice=%q error=%q", st.notice, st.errMsg)
	}
}
