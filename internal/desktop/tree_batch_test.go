package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func selectedTreeRequests(t *testing.T) (*App, *projectState, *ui.Tester, []*core.RequestEntry) {
	t.Helper()
	a, ps := openTestProject(t, "Batch")
	var entries []*core.RequestEntry
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		e, err := ps.project.NewRequest("", name)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	tt := ui.NewTester(a.View, 1100, 820)
	tt.Frame()
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ClickWith(ui.Ctrl, "Beta"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatal(err)
	}
	return a, ps, tt, entries
}

func TestTreeBatchMenuAndDuplicate(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	if tt.HasText(a.msg().Rename) {
		t.Fatal("multi-selection menu must not offer Rename")
	}
	if err := tt.Click(a.msg().Duplicate); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(ps.project.Requests) != 5 {
		t.Fatalf("duplicate copied only part of selection: %d", len(ps.project.Requests))
	}
	if len(ps.requestSelection) != 2 || ps.requestSelection["req:"+entries[0].Request.ID] || ps.requestSelection["req:"+entries[1].Request.ID] {
		t.Fatalf("duplicate results not selected: %v", ps.requestSelection)
	}
	for _, e := range entries[:2] {
		found := false
		for _, copied := range ps.project.Requests {
			if copied.Request.Name == e.Request.Name+" copy" && copied.Request.ID != e.Request.ID {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing duplicate of %s", e.Request.Name)
		}
	}
}

func TestTreeBatchMoveThroughMenu(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	if _, err := ps.project.NewFolder("", "Archive"); err != nil {
		t.Fatal(err)
	}
	// Rebuild the menu after adding a destination.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(a.msg().MoveTo); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight) // ensure the submenu is open
	tt.Key(0, ui.KeyHome)  // root
	tt.Key(0, ui.KeyDown)  // archive
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	for _, e := range entries[:2] {
		if folderRelOfPath(e.RelPath) != "archive" || !ps.project.Store.Exists(e.RelPath) {
			t.Fatalf("%s did not move: %s (%s)", e.Request.Name, e.RelPath, a.status)
		}
	}
	if folderRelOfPath(entries[2].RelPath) != "" {
		t.Fatal("unselected request moved")
	}
	if len(ps.requestSelection) != 2 {
		t.Fatalf("move lost selection: %v", ps.requestSelection)
	}
}

func TestTreeBatchRightClickTargetAndF2(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if ps.renaming != "" {
		t.Fatal("F2 must not rename a single member of a multi-selection")
	}
	if err := tt.RightClick("Gamma"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(a.msg().Rename) || len(ps.requestSelection) != 1 || !ps.requestSelection["req:"+entries[2].Request.ID] {
		t.Fatalf("unselected right-click did not switch to single selection: %v", ps.requestSelection)
	}
	if len(ps.tabs) != 1 {
		t.Fatal("right-click opened a request tab")
	}
	if err := tt.Click(a.msg().Duplicate); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(ps.project.Requests) != 4 {
		t.Fatal("single right-click duplicated the old multi-selection")
	}
}

func TestTreeBatchDeleteAndUndo(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	if err := tt.Click(a.msg().Delete); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(ps.project.Requests) != 1 {
		t.Fatalf("delete left %d requests", len(ps.project.Requests))
	}
	if !a.undoLast() {
		t.Fatal("grouped undo missing")
	}
	tt.Frame()
	for _, e := range entries {
		if ps.project.Requests[e.Request.ID] != e || !ps.project.Store.Exists(e.RelPath) {
			t.Fatalf("undo did not restore %s", e.Request.Name)
		}
	}
	if len(ps.requestSelection) != 2 {
		t.Fatal("undo did not restore grouped selection")
	}
}

func TestTreeBatchCrossWorkspaceMenu(t *testing.T) {
	for _, mode := range []string{core.TransferCopy, core.TransferMove} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(core.GlobalWorkspaceDirEnv, filepath.Join(t.TempDir(), "global"))
			a, ps, tt, entries := selectedTreeRequests(t)
			label := a.msg().CopyToGlobal
			if mode == core.TransferMove {
				label = a.msg().MoveToGlobal
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.transfer == nil || len(a.transfer.plans) != 2 {
				t.Fatalf("preview not grouped: status %s", a.status)
			}
			target := a.transfer.targetApp
			ids := []string{a.transfer.plans[0].TargetID, a.transfer.plans[1].TargetID}
			// Selection changes after opening a preview must not change its target set.
			a.selectRequestEntries(entries[2:])
			tt.Frame()
			if err := tt.Click(a.msg().TransferConfirm); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.transfer != nil {
				t.Fatalf("transfer failed: %s", a.transfer.err)
			}
			for _, id := range ids {
				if target.ps.project.Requests[id] == nil {
					t.Fatalf("missing transferred %s", id)
				}
			}
			want := 3
			if mode == core.TransferMove {
				want = 1
			}
			if len(ps.project.Requests) != want || ps.project.Requests[entries[2].Request.ID] == nil {
				t.Fatalf("source count %d want %d", len(ps.project.Requests), want)
			}
		})
	}
}

func TestTreeBatchGlobalToProjectMenu(t *testing.T) {
	for _, mode := range []string{core.TransferCopy, core.TransferMove} {
		t.Run(mode, func(t *testing.T) {
			a, ps, tt, entries := selectedTreeRequests(t)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			// Use the global workspace menu branch with an open regular destination.
			a.isGlobal = true
			if err := a.mgr.openProject(writeProject(t, "Target project")); err != nil {
				t.Fatal(err)
			}
			var target *App
			for _, candidate := range a.mgr.workspaces {
				if candidate != a && !candidate.isGlobal {
					target = candidate
					break
				}
			}
			if target == nil {
				t.Fatal("destination not open")
			}
			tt.Frame()
			if err := tt.RightClick("Alpha"); err != nil {
				t.Fatal(err)
			}
			label := a.msg().CopyToProject
			if mode == core.TransferMove {
				label = a.msg().MoveToProject
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyRight)
			tt.Key(0, ui.KeyHome)
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.transfer == nil || len(a.transfer.plans) != 2 || a.transfer.targetApp != target {
				t.Fatalf("global batch preview missing: %s", a.status)
			}
			if err := tt.Click(a.msg().TransferConfirm); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.transfer != nil || len(target.ps.project.Requests) != 2 {
				t.Fatalf("global batch did not apply: %s", a.status)
			}
			want := 3
			if mode == core.TransferMove {
				want = 1
			}
			if len(ps.project.Requests) != want || ps.project.Requests[entries[2].Request.ID] == nil {
				t.Fatal("wrong global sources affected")
			}
		})
	}
}

func TestTreeBatchTransferDirtyGuardAndCancel(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	_, targetPS := openTestProject(t, "Target")
	target := &App{ps: targetPS}
	a.beginTransfers(entries[:2], target, core.TransferMove)
	if a.transfer == nil {
		t.Fatal("preview missing")
	}
	// An edit made after opening the preview must still block the whole move.
	ps.openRequest(entries[1])
	ps.activeTab().Dirty = true
	ps.activeTab().URL = "https://unsaved.example"
	a.applyTransfer()
	if a.transfer == nil || a.transfer.err == "" || len(targetPS.project.Requests) != 0 || len(ps.project.Requests) != 3 {
		t.Fatal("dirty member did not block whole move")
	}
	a.cancelTransfer()
	a.beginTransfers(entries[:2], target, core.TransferMove)
	if a.transfer != nil {
		t.Fatal("dirty selection must not open a move preview")
	}
	a.beginTransfers(entries[:2], target, core.TransferCopy)
	if a.transfer == nil || !a.transfer.dirtyCopy {
		t.Fatal("saved-version copy warning missing")
	}
	tt.Frame()
	if err := tt.Click(a.msg().Cancel); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.transfer != nil || len(targetPS.project.Requests) != 0 || len(ps.project.Requests) != 3 {
		t.Fatalf("cancel failed: draft=%v target=%d source=%d status=%s texts=%v", a.transfer != nil, len(targetPS.project.Requests), len(ps.project.Requests), a.status, tt.Texts())
	}
	if ps.activeTab().URL != "https://unsaved.example" || !ps.activeTab().Dirty {
		t.Fatal("cancel lost unsaved editor")
	}
}

func TestTreeBatchDeleteUndoSurfacesConflict(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	if err := tt.Click(a.msg().Delete); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := ps.project.Store.WriteAtomic(entries[1].RelPath, []byte("external recreation")); err != nil {
		t.Fatal(err)
	}
	if !a.undoLast() || a.status == "" {
		t.Fatal("undo conflict was swallowed")
	}
	if ps.project.Store.Exists(entries[0].RelPath) || len(ps.project.Requests) != 1 {
		t.Fatal("undo partially restored batch")
	}
}

func TestTreeBatchPreviewSnapshots(t *testing.T) {
	if os.Getenv("PREVIEW_OUT") == "" {
		t.Skip("set PREVIEW_OUT to export native menu and preview renders")
	}
	for _, dark := range []bool{false, true} {
		a, ps := openTestProject(t, "Batch preview")
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		if dark {
			a.mgr.cfg.setAppearance("Dark")
		} else {
			a.mgr.cfg.setAppearance("Light")
		}
		var entries []*core.RequestEntry
		for _, name := range []string{"查询订单", "更新订单", "删除订单"} {
			e, err := ps.project.NewRequest("", name)
			if err != nil {
				t.Fatal(err)
			}
			entries = append(entries, e)
		}
		tt := ui.NewTester(a.View, 1200, 820)
		tt.Advance(time.Second)
		if err := tt.Click("查询订单"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ClickWith(ui.Ctrl, "更新订单"); err != nil {
			t.Fatal(err)
		}
		if err := tt.RightClick("查询订单"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("batch-menu-dark%v.png", dark))
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		target, targetPS := openTestProject(t, "Target")
		target.ps = targetPS
		a.beginTransfers(entries[:2], target, core.TransferCopy)
		tt.Frame()
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("batch-transfer-dark%v.png", dark))
	}
}

func TestTreeBatchShiftMenuAndDirtyLocalMove(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, err := ps.project.NewFolder("", "Archive"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ClickWith(ui.Shift, "Gamma"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Beta"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(a.msg().Rename) || len(ps.requestSelection) != 3 {
		t.Fatal("Shift range not reflected by context menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tab := ps.tabs[0]
	tab.URL = "https://unsaved.example/local"
	tab.Dirty = true
	a.moveRequestsTo(entries, "archive")
	tt.Frame()
	if !tab.Dirty || tab.URL != "https://unsaved.example/local" || tab.Entry != entries[0] || tab.Baseline != entries[0].BaselineDigest {
		t.Fatal("local batch move lost dirty tab contents or baseline")
	}
	for _, e := range entries {
		if folderRelOfPath(e.RelPath) != "archive" {
			t.Fatal("range not moved")
		}
	}
}

func TestTreeBatchInlineSecretBlocksWholePreview(t *testing.T) {
	a, ps, tt, entries := selectedTreeRequests(t)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	target, targetPS := openTestProject(t, "Target")
	target.ps = targetPS
	req := *entries[1].Request
	http := *req.HTTP
	req.HTTP = &http
	req.HTTP.Headers = []core.KV{{Name: "Authorization", Value: "Bearer test-only-secret"}}
	if _, err := ps.project.SaveRequest(entries[1], &req, entries[1].BaselineDigest); err != nil {
		t.Fatal(err)
	}
	a.beginTransfers(entries[:2], target, core.TransferCopy)
	tt.Frame()
	if a.transfer == nil || !a.transfer.plans[1].Blocked {
		t.Fatal("secret member not blocked")
	}
	if tt.HasText("test-only-secret") {
		t.Fatal("secret value leaked to preview")
	}
	// A disabled confirmation must not transfer even the safe first member.
	if err := tt.Click(a.msg().TransferConfirm); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.transfer == nil || len(targetPS.project.Requests) != 0 {
		t.Fatal("blocked batch partially transferred")
	}
}

func TestTreeBatchPreviewActionsRemainReachable(t *testing.T) {
	for _, zoom := range []float32{1, 2} {
		a, ps := openTestProject(t, "Large batch")
		a.mgr.cfg.cfg.InterfaceScale = zoom
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		target, _ := openTestProject(t, "Target")
		var entries []*core.RequestEntry
		for i := 0; i < 12; i++ {
			e, err := ps.project.NewRequest("", fmt.Sprintf("Request %02d", i))
			if err != nil {
				t.Fatal(err)
			}
			entries = append(entries, e)
		}
		a.beginTransfers(entries, target, core.TransferCopy)
		tt := ui.NewTester(a.View, 800, 640)
		tt.Frame()
		w, h := float32(800), float32(640)
		for _, label := range []string{"transfer-cancel", "transfer-confirm", "transfer-requests"} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
				t.Fatalf("zoom %g clipped %s: %+v window=%gx%g", zoom, label, r, w, h)
			}
		}
		if os.Getenv("PREVIEW_OUT") != "" {
			writeRGBA(t, tt.Image(), os.Getenv("PREVIEW_OUT"), fmt.Sprintf("batch-preview-small-%g.png", zoom))
		}
		if err := tt.Click("transfer-cancel"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.transfer != nil {
			t.Fatal("cancel not reachable with long batch preview")
		}
	}
}
