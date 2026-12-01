package desktop

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func TestTreeRenameSavesOnEscapeAndBlur(t *testing.T) {
	for _, end := range []string{"escape", "other-request", "blank", "settings", "history"} {
		t.Run(end, func(t *testing.T) {
			a, ps := openTestProject(t, "Rename exits")
			first, err := ps.project.NewRequest("", "Alpha")
			if err != nil {
				t.Fatal(err)
			}
			second, err := ps.project.NewRequest("", "Beta")
			if err != nil {
				t.Fatal(err)
			}
			tt := ui.NewTester(a.View, 1200, 820)
			tt.Advance(time.Second)
			if err := tt.Click("Alpha"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyF2)
			if !tt.Focused(a.msg().Rename) {
				t.Fatal("F2 did not focus editor")
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("Updated name")
			switch end {
			case "escape":
				tt.Key(0, ui.KeyEscape)
			case "other-request":
				if err := tt.Click("Beta"); err != nil {
					t.Fatal(err)
				}
			case "blank":
				tt.ClickAt(1050, 780)
			case "settings":
				if err := tt.Click(a.msg().Settings); err != nil {
					t.Fatal(err)
				}
			case "history":
				if err := tt.Click(a.msg().HistoryLabel); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			if ps.renaming != "" || first.Request.Name != "Updated name" {
				t.Fatalf("rename not committed on %s: name=%q editor=%q status=%q", end, first.Request.Name, ps.renaming, a.status)
			}
			if end == "other-request" && (ps.sel != "req:"+second.Request.ID || ps.activeTab().Entry != second) {
				t.Fatal("committing previous rename stole new selection")
			}
			disk, err := core.OpenProject(ps.root)
			if err != nil {
				t.Fatal(err)
			}
			if disk.Requests[first.Request.ID].Request.Name != "Updated name" {
				t.Fatal("rename not persisted")
			}
		})
	}
}

func TestTreeRenameBlurValidationKeepsDraft(t *testing.T) {
	a, ps := openTestProject(t, "Rejected rename")
	e, err := ps.project.NewRequest("", "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	ps.sel = "req:" + e.Request.ID
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Key(0, ui.KeyF2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.ClickAt(1050, 780)
	tt.Frame()
	if ps.renaming == "" || ps.renameText != "" || a.status == "" || e.Request.Name != "Alpha" {
		t.Fatalf("validation lost draft/error: rename=%q text=%q status=%q", ps.renaming, ps.renameText, a.status)
	}
	if err := tt.Click(a.msg().Rename); err != nil {
		t.Fatal(err)
	}
	tt.Type("Fixed")
	tt.Key(0, ui.KeyEscape)
	if ps.renaming != "" || !strings.Contains(e.Request.Name, "Fixed") {
		t.Fatalf("could not recover draft: %s", fmt.Sprint(e.Request.Name))
	}
}

// Use rendered rows and pointer modifiers, not internal selection setters.
func TestTreeRequestModifierSelection(t *testing.T) {
	a, ps := openTestProject(t, "Multi select")
	ids := map[string]string{}
	for _, name := range []string{"Alpha", "Beta", "Gamma", "Omega"} {
		e, err := ps.project.NewRequest("", name)
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = "req:" + e.Request.ID
	}
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Advance(time.Second)
	click := func(mod ui.Modifiers, name string) {
		t.Helper()
		if err := tt.ClickWith(mod, name); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...string) {
		t.Helper()
		for name, id := range ids {
			selected := false
			for _, n := range want {
				selected = selected || n == name
			}
			if a.requestSelected(id) != selected {
				t.Fatalf("selection %s=%v, want %v (%v)", name, a.requestSelected(id), selected, want)
			}
		}
	}
	click(0, "Alpha")
	check("Alpha")
	opened := len(ps.tabs)
	click(ui.Ctrl, "Gamma")
	check("Alpha", "Gamma")
	click(ui.Ctrl, "Alpha")
	check("Gamma")
	click(ui.Ctrl, "Alpha")
	check("Alpha", "Gamma")
	click(ui.Shift, "Gamma")
	check("Alpha", "Beta", "Gamma")
	click(ui.Ctrl|ui.Shift, "Omega")
	check("Alpha", "Beta", "Gamma", "Omega")
	if len(ps.tabs) != opened {
		t.Fatal("modifier selection opened more tabs")
	}
	click(0, "Beta")
	check("Beta")
	if ps.activeTab().Entry.Request.Name != "Beta" {
		t.Fatal("ordinary click did not open request")
	}
	// The visible subset defines the range; hidden matches must be removed.
	a.filterQuery = "Omega"
	tt.Frame()
	check()
	a.filterQuery = ""
	tt.Frame()
	tt.Advance(time.Second)
	click(ui.Shift, "Omega")
	check("Omega")
}

func TestTreeRequestSelectionFoldersAndIsolation(t *testing.T) {
	a, ps := openTestProject(t, "Selection folders")
	folder, err := ps.project.NewFolder("", "Group")
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := ps.project.NewRequest("", "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := ps.project.NewRequest("group", "Beta")
	if err != nil {
		t.Fatal(err)
	}
	gamma, err := ps.project.NewRequest("group", "Gamma")
	if err != nil {
		t.Fatal(err)
	}
	ps.expanded[folder.RelPath] = true
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Advance(time.Second)
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ClickWith(ui.Shift, "Gamma"); err != nil {
		t.Fatal(err)
	}
	for _, e := range []*core.RequestEntry{alpha, beta, gamma} {
		if !a.requestSelected("req:" + e.Request.ID) {
			t.Fatalf("missing %s from visible range", e.Request.Name)
		}
	}
	if err := tt.Click("Group"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(ps.requestSelection) != 0 || ps.requestAnchor != "" {
		t.Fatal("folder click did not clear request selection")
	}
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ClickWith(ui.Shift, "Alpha"); err != nil {
		t.Fatal(err)
	}
	if len(ps.requestSelection) != 1 {
		t.Fatal("collapsed children leaked into range")
	}
	// State is per project, not shared by another live window.
	b, _ := openTestProject(t, "Other project")
	if len(b.ps.requestSelection) != 0 || b.ps.requestAnchor != "" {
		t.Fatal("selection leaked to another project")
	}
	// An independent action selecting a request replaces the old multi-set.
	ps.expanded[folder.RelPath] = true
	ps.sel = "req:" + beta.Request.ID
	tt.Frame()
	if !a.requestSelected(ps.sel) || a.requestSelected("req:"+alpha.Request.ID) {
		t.Fatal("external selection left stale highlight")
	}
}

func TestTreeRenameBlurAfterIMECommit(t *testing.T) {
	a, ps := openTestProject(t, "IME rename")
	e, err := ps.project.NewRequest("", "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	ps.sel = "req:" + e.Request.ID
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Key(0, ui.KeyF2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("zhong", 5)
	tt.Frame()
	if ps.renaming == "" || e.Request.Name != "Alpha" {
		t.Fatal("virtual composition was persisted")
	}
	tt.Type("中文")
	tt.ClickAt(1050, 780)
	tt.Frame()
	if ps.renaming != "" || e.Request.Name != "中文" {
		t.Fatalf("IME committed name not saved on blur: %q rename=%q", e.Request.Name, ps.renaming)
	}
}

func TestTreeRenameConflictOnBlurKeepsInput(t *testing.T) {
	a, ps := openTestProject(t, "Conflict rename")
	e, err := ps.project.NewRequest("", "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	ps.sel = "req:" + e.Request.ID
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Key(0, ui.KeyF2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Keep my draft")
	data, _, err := ps.project.Store.Read(e.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	writeProjectFile(t, ps, e.RelPath, string(data)+"\n# external edit\n")
	tt.ClickAt(1050, 780)
	tt.Frame()
	if ps.renaming == "" || ps.renameText != "Keep my draft" || a.status == "" || e.Request.Name != "Alpha" {
		t.Fatal("conflicting blur lost input or overwrote disk")
	}
	persisted := readProjectFile(t, ps, e.RelPath)
	if !strings.Contains(persisted, "# external edit") || strings.Contains(persisted, "Keep my draft") {
		t.Fatal("conflict overwrote file")
	}
}

func TestTreeRequestModifierHighlight(t *testing.T) {
	a, ps := openTestProject(t, "Highlight")
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		if _, err := ps.project.NewRequest("", name); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Advance(time.Second)
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ClickWith(ui.Cmd, "Gamma"); err != nil {
		t.Fatal(err)
	}
	tt.Move(1000, 780)
	tt.Advance(time.Second)
	arow, _ := tt.Find("tree-row:req:alpha")
	brow, _ := tt.Find("tree-row:req:beta")
	grow, _ := tt.Find("tree-row:req:gamma")
	if arow.W == 0 || brow.W == 0 || grow.W == 0 {
		t.Fatal("missing tree rows")
	}
	pixel := func(r ui.Rect) [4]uint8 {
		c := tt.Image().RGBAAt(int(r.X+r.W-12), int(r.Y+r.H/2))
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), "sidebar-multiselection.png")
	if pixel(arow) != pixel(grow) || pixel(arow) == pixel(brow) {
		t.Fatalf("multi-selection not visibly highlighted: a=%v b=%v g=%v set=%v rect=%+v/%+v/%+v", pixel(arow), pixel(brow), pixel(grow), ps.requestSelection, arow, brow, grow)
	}
}
