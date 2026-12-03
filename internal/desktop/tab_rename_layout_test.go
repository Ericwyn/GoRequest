package desktop

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestTabRenameSavesWhenLeavingEditor(t *testing.T) {
	for _, end := range []string{"blank", "other-tab", "other-request", "url", "mouse-leave", "keyboard-tab", "window-blur"} {
		t.Run(end, func(t *testing.T) {
			a, ps := openTestProject(t, "Rename exits")
			tabs := openRequestTabs(t, ps, "Alpha", "Beta")
			tab := tabs[0]
			tt := ui.NewTester(a.View, 1300, 900)
			tt.Advance(time.Second)
			doubleClickTab(t, tt, tab)
			if !tt.Focused(a.msg().Rename) {
				t.Fatal("rename input not focused")
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("推荐-flow config 获取")
			switch end {
			case "blank":
				tt.ClickAt(1200, 850)
			case "other-tab":
				if err := tt.Click(tabDisplayLabel(tabs[1])); err != nil {
					t.Fatal(err)
				}
			case "other-request":
				if err := tt.Click("Beta"); err != nil {
					t.Fatal(err)
				}
			case "url":
				if err := tt.Click("request URL"); err != nil {
					t.Fatal(err)
				}
			case "mouse-leave":
				field, _ := tt.Find(a.msg().Rename)
				tt.Move(field.X+field.W/2, field.Y+field.H/2)
				tt.Move(1200, 850)
			case "keyboard-tab":
				tt.Key(0, ui.KeyTab)
			case "window-blur":
				tt.SetFocused(false)
			}
			tt.Frame()
			if tab.renaming || tab.Title != "推荐-flow config 获取" {
				t.Fatalf("did not finish: renaming=%v title=%q", tab.renaming, tab.Title)
			}
			disk, err := core.OpenProject(ps.root)
			if err != nil {
				t.Fatal(err)
			}
			if disk.Requests[tab.Entry.Request.ID].Request.Name != tab.Title {
				t.Fatal("name not persisted")
			}
			if tab.Dirty {
				t.Fatal("title-only saved rename left request dirty")
			}
			if end == "other-tab" || end == "other-request" {
				if ps.activeTab() != tabs[1] {
					t.Fatal("rename stole new selection")
				}
			}
		})
	}
}

func TestTabRenameTextFitsAndKVRowsHaveSpace(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, size := range []int{14, 18, 20} {
			for _, zoom := range []float32{1, 1.3, 2} {
				t.Run(fmt.Sprintf("dark%v-size%d-zoom%g", dark, size, zoom), func(t *testing.T) {
					a, tab := headerLayoutFixture(t)
					a.mgr.cfg.cfg.InterfaceFontSize = size
					a.mgr.cfg.cfg.InterfaceScale = zoom
					a.mgr.cfg.cfg.InterfaceFont = installedFontCatalog().resolve("Noto Sans CJK SC", "")
					a.mgr.cfg.cfg.Appearance = "Light"
					if dark {
						a.mgr.cfg.cfg.Appearance = "Dark"
					}
					tt := ui.NewTester(a.View, 1800, 1800)
					tt.Advance(time.Second)
					doubleClickTab(t, tt, tab)
					tt.Key(ui.Cmd, ui.KeyA)
					tt.Type("推荐-flow config 获取")
					field, ok := tt.Find(a.msg().Rename)
					caret, active := tt.TextCaret()
					if !ok || !active || caret.Y < field.Y+zoom || caret.Y+caret.H > field.Y+field.H-zoom+.5 {
						t.Fatalf("text clipped: field=%+v caret=%+v active=%v", field, caret, active)
					}
					if math.Abs(float64(caret.Y+caret.H/2-field.Y-field.H/2)) > 2*float64(zoom) {
						t.Fatalf("text off-center: field=%+v caret=%+v", field, caret)
					}
					tt.Key(0, ui.KeyEscape)
					for _, kind := range []kvKind{kvHeader, kvQuery} {
						rows := tab.HeaderRows
						tab.Section = 2
						if kind == kvQuery {
							tab.QueryRows = rows
							tab.Section = 0
						}
						tt.Frame()
						for i, row := range rows {
							value, found := tt.Find("kv-value:" + row.ID)
							key, keyFound := tt.Find("kv-key:" + row.ID)
							if !found || !keyFound {
								t.Fatal("missing row inputs")
							}
							if key.H != value.H {
								t.Fatal("unequal key/value height")
							}
							if err := tt.Click("kv-value:" + row.ID); err != nil {
								t.Fatal(err)
							}
							caret, active := tt.TextCaret()
							if !active || caret.Y < value.Y || caret.Y+caret.H > value.Y+value.H+.5 {
								t.Fatalf("value text clipped: field=%+v caret=%+v", value, caret)
							}
							if i > 0 {
								prev, _ := tt.Find("kv-value:" + rows[i-1].ID)
								gap := value.Y - prev.Y - prev.H
								// The compact table intentionally uses a 2 DIP
								// breathing gap plus its row hairline instead of
								// separate 32 DIP form fields.
								if gap < zoom-.5 {
									t.Fatalf("row inputs touch: gap=%g zoom=%g", gap, zoom)
								}
								if value.X != prev.X || value.W != prev.W {
									t.Fatal("value column misaligned")
								}
							}
						}
					}
					if out := os.Getenv("PREVIEW_OUT"); out != "" && size == 14 {
						tt.Advance(time.Second) // Start a fresh double-click sequence.
						doubleClickTab(t, tt, tab)
						if !tab.renaming {
							t.Fatal("preview did not enter rename")
						}
						tt.Key(ui.Cmd, ui.KeyA)
						tt.Type("推荐-flow config 获取")
						tt.Frame()
						tt.Advance(time.Second)
						if !tab.renaming || !tt.Focused(a.msg().Rename) {
							t.Fatal("preview lost rename mode")
						}
						writeRGBA(t, tt.Image(), out, fmt.Sprintf("rename-and-params-dark%v-zoom%g.png", dark, zoom))
						tab.Section = 2
						tt.Frame()
						tt.Advance(time.Second)
						if !tab.renaming {
							t.Fatal("stationary pointer must not exit rename after layout")
						}
						writeRGBA(t, tt.Image(), out, fmt.Sprintf("rename-and-headers-dark%v-zoom%g.png", dark, zoom))
					}
				})
			}
		}
	}
}

func TestTabRenameDoesNotSaveOtherDraftEdits(t *testing.T) {
	a, ps := openTestProject(t, "Dirty rename")
	tab := openRequestTabs(t, ps, "Alpha")[0]
	originalURL := tab.URL
	tab.URL = "https://example.com/unsaved"
	tab.Dirty = true
	tt := ui.NewTester(a.View, 1200, 900)
	tt.Advance(time.Second)
	doubleClickTab(t, tt, tab)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("New title")
	tt.ClickAt(1100, 850)
	tt.Frame()
	if tab.renaming || tab.Title != "New title" || !tab.Dirty || tab.URL != "https://example.com/unsaved" {
		t.Fatal("title rename changed other drafts")
	}
	disk, err := core.OpenProject(ps.root)
	if err != nil {
		t.Fatal(err)
	}
	saved := disk.Requests[tab.Entry.Request.ID].Request
	if saved.Name != "New title" || saved.HTTP.URL != originalURL {
		t.Fatalf("persisted unrelated draft: %+v", saved)
	}
	if err := ps.saveTab(tab); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tab.Entry.Request.HTTP.URL, "unsaved") {
		t.Fatal("baseline not updated for subsequent save")
	}
}

func TestTabRenameCompositionAndDragDoNotCommitEarly(t *testing.T) {
	for _, mode := range []string{"composition", "drag"} {
		t.Run(mode, func(t *testing.T) {
			a, ps := openTestProject(t, "Rename input")
			tab := openRequestTabs(t, ps, "Alpha")[0]
			tt := ui.NewTester(a.View, 1200, 900)
			tt.Advance(time.Second)
			doubleClickTab(t, tt, tab)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("Draft")
			field, _ := tt.Find(a.msg().Rename)
			if mode == "composition" {
				tt.Compose("zhong", 5)
				tt.Move(1100, 850)
				tt.Frame()
				if !tab.renaming || tab.Title != "Alpha" {
					t.Fatal("pointer exit saved unfinished IME composition")
				}
				tt.Type("中")
			} else {
				tt.Press(field.X+field.W/2, field.Y+field.H/2)
				tt.Move(1100, 850)
				tt.Frame()
				if !tab.renaming {
					t.Fatal("drag selection prematurely closed editor")
				}
				tt.Release(1100, 850)
			}
			tt.Frame()
			if tab.renaming {
				t.Fatal("completed input did not finish pending exit")
			}
			want := "Draft"
			if mode == "composition" {
				want += "中"
			}
			if tab.Title != want {
				t.Fatalf("committed title=%q want %q", tab.Title, want)
			}
		})
	}
}

func TestTabRenameConflictKeepsDraftAndDisk(t *testing.T) {
	a, ps := openTestProject(t, "Rename conflict")
	tab := openRequestTabs(t, ps, "Alpha")[0]
	if err := a.InitFileSync(); err != nil {
		t.Fatal(err)
	}
	defer a.StopFileSync()
	original, _, err := ps.project.Store.Read(tab.Entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	external := append([]byte("# external edit\n"), original...)
	if err := ps.project.Store.WriteAtomic(tab.Entry.RelPath, external); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1200, 900)
	tt.Advance(time.Second)
	doubleClickTab(t, tt, tab)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("New title")
	tt.ClickAt(1100, 850)
	tt.Advance(time.Second)
	if !tab.renaming || tab.renameText != "New title" || tab.Title != "Alpha" || a.status == "" {
		t.Fatalf("conflict lost draft: rename=%v text=%q title=%q status=%q", tab.renaming, tab.renameText, tab.Title, a.status)
	}
	after, _, err := ps.project.Store.Read(tab.Entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(external) {
		t.Fatal("rename overwrote external edit")
	}
}

func TestTabRenameRecordsLocalWriteAndPreservesYAML(t *testing.T) {
	a, ps := openTestProject(t, "Rename sync")
	tab := openRequestTabs(t, ps, "Alpha")[0]
	original, _, err := ps.project.Store.Read(tab.Entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	commented := append([]byte("# keep this comment\n"), original...)
	if err := ps.project.Store.WriteAtomic(tab.Entry.RelPath, commented); err != nil {
		t.Fatal(err)
	}
	tab.Baseline = core.Digest(commented)
	tab.Entry.BaselineDigest = tab.Baseline
	if err := a.InitFileSync(); err != nil {
		t.Fatal(err)
	}
	defer a.StopFileSync()
	tab.Timeout = "77s"
	tab.Dirty = true
	tt := ui.NewTester(a.View, 1200, 900)
	tt.Advance(time.Second)
	doubleClickTab(t, tt, tab)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Saved title")
	tt.ClickAt(1100, 850)
	tt.Frame()
	after, _, err := ps.project.Store.Read(tab.Entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), "# keep this comment") || !strings.Contains(string(after), "Saved title") {
		t.Fatal("rename did not preserve YAML/name")
	}
	if _, err := a.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if a.ConflictForTab(tab) != nil || !tab.Dirty || tab.Timeout != "77s" {
		t.Fatal("local rename created conflict or discarded draft")
	}
}

func TestTabRenameSecondEditAndCloseKeepNames(t *testing.T) {
	a, ps := openTestProject(t, "Rename switching")
	tabs := openRequestTabs(t, ps, "Alpha", "Beta")
	if err := beginTabRename(ps, tabs[0]); err != nil {
		t.Fatal(err)
	}
	tabs[0].renameText = "Saved Alpha"
	if err := beginTabRename(ps, tabs[1]); err != nil {
		t.Fatal(err)
	}
	if tabs[0].renaming || tabs[0].Title != "Saved Alpha" {
		t.Fatal("beginning another rename discarded first draft")
	}
	tabs[1].renameText = "Saved Beta"
	a.startClose(ps, []*Tab{tabs[1]})
	if ps.indexOfTab(tabs[1]) >= 0 {
		t.Fatal("clean renamed tab did not close")
	}
	disk, err := core.OpenProject(ps.root)
	if err != nil {
		t.Fatal(err)
	}
	for i, tab := range tabs {
		want := []string{"Saved Alpha", "Saved Beta"}[i]
		if disk.Requests[tab.Entry.Request.ID].Request.Name != want {
			t.Fatal("rename lost on navigation/close")
		}
	}
}
