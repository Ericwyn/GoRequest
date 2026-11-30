package core

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func batchRequests(t *testing.T, p *Project, names ...string) []*RequestEntry {
	t.Helper()
	var entries []*RequestEntry
	for _, name := range names {
		e, err := p.NewRequest("", name)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	return entries
}

func assertRequestsOnDisk(t *testing.T, p *Project, entries []*RequestEntry) {
	t.Helper()
	reloaded, err := OpenProject(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		saved := reloaded.Requests[e.Request.ID]
		if p.Requests[e.Request.ID] != e || saved == nil || saved.RelPath != e.RelPath {
			t.Fatalf("request %s missing or stale after reload", e.Request.ID)
		}
	}
}

func TestRequestBatchDuplicateIsIndependentAndUnique(t *testing.T) {
	p := newWorkspaceProject(t, "Batch")
	entries := batchRequests(t, p, "Same", "Same", "Untouched")
	entries[0].Request.HTTP.Headers = []KV{{Name: "X-Test", Value: "original"}}
	if _, err := p.SaveRequest(entries[0], entries[0].Request, entries[0].BaselineDigest); err != nil {
		t.Fatal(err)
	}
	copied, err := p.DuplicateRequests(entries[:2])
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 2 || copied[0].Request.ID == copied[1].Request.ID || copied[0].RelPath == copied[1].RelPath {
		t.Fatalf("batch identities collided: %+v", copied)
	}
	copied[0].Request.HTTP.Headers[0].Value = "changed"
	if entries[0].Request.HTTP.Headers[0].Value != "original" {
		t.Fatal("duplicate shares mutable nested request data")
	}
	assertRequestsOnDisk(t, p, append(entries, copied...))
}

func TestRequestBatchMovePreservesBytesAndInheritance(t *testing.T) {
	p := newWorkspaceProject(t, "Batch")
	entries := batchRequests(t, p, "Alpha", "Beta", "Untouched")
	folder, err := p.NewFolder("", "Archive")
	if err != nil {
		t.Fatal(err)
	}
	p.colByDir[folder.RelPath].Variables = map[string]string{"scope": "archive"}
	before := map[string][]byte{}
	for _, e := range entries[:2] {
		data, _, err := p.Store.Read(e.RelPath)
		if err != nil {
			t.Fatal(err)
		}
		before[e.Request.ID] = data
	}
	if err := p.MoveRequests(entries[:2], "archive"); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries[:2] {
		data, _, err := p.Store.Read(e.RelPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, before[e.Request.ID]) || e.CollectionVars["scope"] != "archive" || filepath.Dir(e.RelPath) != "collections/archive" {
			t.Fatalf("move changed content or inheritance: %+v", e)
		}
	}
	if filepath.Dir(entries[2].RelPath) != "collections" {
		t.Fatal("unselected request moved")
	}
	assertRequestsOnDisk(t, p, entries)
}

func TestRequestBatchConflictLeavesWholeSelectionUntouched(t *testing.T) {
	for _, operation := range []string{"duplicate", "move", "delete"} {
		t.Run(operation, func(t *testing.T) {
			p := newWorkspaceProject(t, "Batch")
			entries := batchRequests(t, p, "Alpha", "Beta")
			if _, err := p.NewFolder("", "Archive"); err != nil {
				t.Fatal(err)
			}
			changed := []byte("# external change\n")
			original, _, err := p.Store.Read(entries[1].RelPath)
			if err != nil {
				t.Fatal(err)
			}
			changed = append(changed, original...)
			if err := os.WriteFile(filepath.Join(p.Store.Root, entries[1].RelPath), changed, 0600); err != nil {
				t.Fatal(err)
			}
			switch operation {
			case "duplicate":
				_, err = p.DuplicateRequests(entries)
			case "move":
				err = p.MoveRequests(entries, "archive")
			case "delete":
				_, err = p.DeleteRequests(entries)
			}
			if err == nil {
				t.Fatal("external edit must stop entire batch")
			}
			if len(p.Requests) != 2 {
				t.Fatal("indexes partially changed")
			}
			for _, e := range entries {
				if !p.Store.Exists(e.RelPath) || filepath.Dir(e.RelPath) != "collections" {
					t.Fatal("source partially removed/moved")
				}
			}
			loaded, err := OpenProject(p.Dir)
			if err != nil || len(loaded.Requests) != 2 {
				t.Fatalf("disk partially changed: %v", err)
			}
			data, _, _ := p.Store.Read(entries[1].RelPath)
			if !bytes.Equal(data, changed) {
				t.Fatal("external edit overwritten")
			}
		})
	}
}

func TestRequestBatchMoveTargetCollisionIsAtomic(t *testing.T) {
	p := newWorkspaceProject(t, "Batch")
	entries := batchRequests(t, p, "Alpha", "Beta")
	if _, err := p.NewFolder("", "Archive"); err != nil {
		t.Fatal(err)
	}
	conflict, err := p.NewRequest("archive", "Beta")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.MoveRequests(entries, "archive"); err == nil {
		t.Fatal("target collision must block all moves")
	}
	assertRequestsOnDisk(t, p, append(entries, conflict))
	for _, e := range entries {
		if filepath.Dir(e.RelPath) != "collections" {
			t.Fatal("earlier request partially moved")
		}
	}
}

func TestRequestBatchDeleteUndoConflictAndOrder(t *testing.T) {
	p := newWorkspaceProject(t, "Batch")
	entries := batchRequests(t, p, "Alpha", "Beta", "Gamma")
	oldOrder := slices.Clone(p.Order)
	snapshot, err := p.DeleteRequests(entries[:2])
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Requests) != 1 {
		t.Fatal("incomplete batch delete")
	}
	external := []byte("external file must not be overwritten")
	if err := p.Store.WriteAtomic(entries[1].RelPath, external); err != nil {
		t.Fatal(err)
	}
	if err := snapshot.Restore(); err == nil {
		t.Fatal("undo must reject recreated file")
	}
	if p.Store.Exists(entries[0].RelPath) || len(p.Requests) != 1 {
		t.Fatal("undo partially restored selection")
	}
	data, digest, err := p.Store.Read(entries[1].RelPath)
	if err != nil || !bytes.Equal(data, external) {
		t.Fatal("undo overwrote external file")
	}
	if err := p.Store.RemoveChecked(entries[1].RelPath, digest); err != nil {
		t.Fatal(err)
	}
	if err := snapshot.Restore(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Order, oldOrder) {
		t.Fatalf("undo changed ordering: %v", p.Order)
	}
	assertRequestsOnDisk(t, p, entries)
}

func TestRequestBatchTransferReservesPathsAndIDs(t *testing.T) {
	for _, mode := range []string{TransferCopy, TransferMove} {
		t.Run(mode, func(t *testing.T) {
			src, dst := newWorkspaceProject(t, "Source"), newWorkspaceProject(t, "Target")
			var entries []*RequestEntry
			for _, folder := range []string{"one", "two"} {
				if _, err := src.NewFolder("", folder); err != nil {
					t.Fatal(err)
				}
				e, err := src.NewRequest(folder, "Same")
				if err != nil {
					t.Fatal(err)
				}
				entries = append(entries, e)
			}
			plans, err := PlanRequestTransfers(src, dst, entries, mode)
			if err != nil {
				t.Fatal(err)
			}
			if plans[0].TargetID == plans[1].TargetID || plans[0].TargetRel == plans[1].TargetRel {
				t.Fatal("preview did not reserve batch identities and paths")
			}
			if err := ApplyRequestTransfers(plans); err != nil {
				t.Fatal(err)
			}
			loaded, err := OpenProject(dst.Dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(dst.Requests) != 2 || len(loaded.Requests) != 2 {
				t.Fatal("batch not fully transferred")
			}
			for _, plan := range plans {
				if (plan.TargetID == plan.Entry.Request.ID) != (mode == TransferMove) {
					t.Fatal("transfer ID rule violated")
				}
				if mode == TransferMove && src.Store.Exists(plan.Entry.RelPath) {
					t.Fatal("move source still exists")
				}
			}
		})
	}
}

func TestRequestBatchTransferBlocksAllOnAnyConflict(t *testing.T) {
	for _, failure := range []string{"external-source", "target-file", "target-id", "inline-secret"} {
		for _, mode := range []string{TransferCopy, TransferMove} {
			t.Run(failure+"/"+mode, func(t *testing.T) {
				src, dst := newWorkspaceProject(t, "Source"), newWorkspaceProject(t, "Target")
				entries := batchRequests(t, src, "Alpha", "Beta")
				plans, err := PlanRequestTransfers(src, dst, entries, mode)
				if err != nil {
					t.Fatal(err)
				}
				switch failure {
				case "external-source":
					content, _, _ := src.Store.Read(entries[1].RelPath)
					if err := src.Store.WriteAtomic(entries[1].RelPath, append([]byte("# external\n"), content...)); err != nil {
						t.Fatal(err)
					}
				case "target-file":
					if err := dst.Store.WriteAtomic(plans[1].TargetRel, []byte("existing file")); err != nil {
						t.Fatal(err)
					}
				case "target-id":
					dst.Requests[plans[1].TargetID] = entries[1]
				case "inline-secret":
					req := *entries[1].Request
					http := *req.HTTP
					req.HTTP = &http
					req.HTTP.Headers = []KV{{Name: "Authorization", Value: "Bearer test-only-secret"}}
					if _, err := src.SaveRequest(entries[1], &req, entries[1].BaselineDigest); err != nil {
						t.Fatal(err)
					}
				}
				if err := ApplyRequestTransfers(plans); err == nil {
					t.Fatal("one failing member must block whole transfer")
				}
				for _, e := range entries {
					if src.Requests[e.Request.ID] != e || !src.Store.Exists(e.RelPath) {
						t.Fatal("source partially removed")
					}
				}
				if dst.Store.Exists(plans[0].TargetRel) {
					t.Fatal("first member leaked into destination")
				}
			})
		}
	}
}
