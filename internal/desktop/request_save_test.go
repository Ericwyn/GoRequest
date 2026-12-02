package desktop

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestRequestSaveSplitPlacementAndSave(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, zoom := range []float32{1, 1.3, 2} {
			a, ps := openTestProject(t, "Save placement")
			a.mgr.cfg.cfg.Language = string(lang)
			a.mgr.cfg.cfg.InterfaceScale = zoom
			tab := openRequestTabs(t, ps, "Draft")[0]
			tab.URL = "https://api.example.com/draft"
			tab.Dirty = true
			tt := ui.NewTester(a.View, int(1290*zoom), int(780*zoom))
			tt.Advance(time.Second)
			save, ok := tt.Find("request-save-split")
			if !ok {
				t.Fatal("missing save split")
			}
			send, ok := tt.Find("send-split")
			if !ok || save.X < send.X+send.W || math.Abs(float64(save.Y-send.Y)) > .1 || math.Abs(float64(save.H-send.H)) > .1 {
				t.Fatalf("save must align to right of Send: save=%+v send=%+v", save, send)
			}
			header, _ := tt.Find("workspace-header")
			if save.Y < header.Y+header.H {
				t.Fatal("save remains in header")
			}
			if err := tt.Click(a.msg().Save + " ⌘S"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if tab.Dirty || tab.Entry.Request.HTTP.URL != tab.URL {
				t.Fatal("save did not persist editor")
			}
			if _, ok := tt.Find("request-save-split"); !ok {
				t.Fatal("clean request must retain Save As access")
			}
			if err := tt.Click(a.msg().SaveOptions); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasText(a.msg().SaveAs) {
				t.Fatal("save dropdown missing Save As")
			}
		}
	}
}

func TestRequestSaveAsFromDropdownPreservesOriginal(t *testing.T) {
	a, ps := openTestProject(t, "Save As")
	tab := openRequestTabs(t, ps, "Original")[0]
	original, _, err := ps.project.Store.Read(tab.Entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	tab.URL = "https://api.example.com/unsaved-copy"
	tab.Method = "POST"
	bs := ensureBodyState(tab, a)
	bs.modeIdx = uiBodyModeIndex(core.BodyJSON)
	bs.inlineJSON = `{"draft":true}`
	bs.markMutated(tab)
	tt := ui.NewTester(a.View, 1290, 780)
	tt.Frame()
	if err := tt.Click(a.msg().SaveOptions); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(a.msg().SaveAs); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.saveAs == nil || !a.saveAs.open {
		t.Fatal("Save As modal missing")
	}
	a.saveAs.name = "Draft copy"
	if err := tt.Click("confirm-save-as"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.saveAs.open {
		t.Fatalf("Save As failed: %s", a.saveAs.err)
	}
	copied := ps.activeTab()
	if copied == tab || copied.Entry.Request.ID == tab.Entry.Request.ID {
		t.Fatal("Save As did not create independent request")
	}
	if copied.URL != tab.URL || copied.Method != "POST" || !strings.Contains(copied.BodyText, "draft") {
		t.Fatalf("copy lost editor snapshot: %+v", copied.Entry.Request)
	}
	after, _, _ := ps.project.Store.Read(tab.Entry.RelPath)
	if !bytes.Equal(original, after) || !tab.Dirty {
		t.Fatal("Save As changed or cleared original")
	}
}

func TestRequestSaveAsValidationAndCancel(t *testing.T) {
	a, ps := openTestProject(t, "Save As validation")
	tab := openRequestTabs(t, ps, "Original")[0]
	count := len(ps.project.Requests)
	a.openRequestSaveAs(tab)
	a.saveAs.name = " "
	a.submitRequestSaveAs()
	if a.saveAs.err == "" || !a.saveAs.open || len(ps.project.Requests) != count {
		t.Fatal("empty name must not create a request")
	}
	tt := ui.NewTester(func(c *ui.Context) { a.applyTheme(c); a.requestSaveAsModal(c, c.Theme()) }, 900, 600)
	tt.Frame()
	if err := tt.Click(a.msg().Cancel); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.saveAs.open || len(ps.project.Requests) != count {
		t.Fatal("cancel created a copy")
	}
}

func TestRequestSavePreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT for native renders")
	}
	for _, dark := range []bool{false, true} {
		a := setupPreviewProject(t, dark)
		a.sidebarHidden = true
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		a.ps.active = 0
		a.ps.activeTab().Dirty = true
		tt := ui.NewTester(a.View, 1290, 780)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("request-save-dark%v.png", dark))
		if err := tt.Click(a.msg().SaveOptions); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("request-save-menu-dark%v.png", dark))
		if err := tt.Click(a.msg().SaveAs); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("request-save-as-dark%v.png", dark))
	}
}

func TestDocumentSaveLivesInEditor(t *testing.T) {
	a, ps := openTestProject(t, "Document save")
	tab := openDocForTest(t, ps, "docs/guide.md", docGuideSrc)
	tt := ui.NewTester(a.View, 1400, 900)
	tt.Advance(time.Second)
	tab.DocEditor.Select(0, 0)
	tab.DocEditor.Insert("edited\n")
	tt.Frame()
	tt.Advance(time.Second)
	save, ok := tt.Find(a.msg().Save + " ⌘S")
	if !ok {
		t.Fatalf("document lost manual save dirty=%v modified=%v texts=%v", tab.Dirty, tab.DocEditor.Buffer.Modified(), tt.Texts())
	}
	header, _ := tt.Find("workspace-header")
	if save.Y < header.Y+header.H {
		t.Fatal("document save remains in global header")
	}
	if err := tt.Click(a.msg().Save + " ⌘S"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.Dirty {
		t.Fatalf("document did not save: %s", a.status)
	}
	data, _, err := ps.project.Store.Read(tab.DocRel)
	if err != nil || !strings.HasPrefix(string(data), "edited\n") {
		t.Fatalf("document content not saved: %s %v", data, err)
	}
}
