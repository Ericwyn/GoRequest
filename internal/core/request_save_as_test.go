package core

import (
	"bytes"
	"testing"
)

func TestSaveRequestAsIndependentSnapshot(t *testing.T) {
	_, p := mustNewProject(t, "Save As")
	original, err := p.NewRequest("", "Original")
	if err != nil {
		t.Fatal(err)
	}
	before, _, _ := p.Store.Read(original.RelPath)
	snapshot := *original.Request
	http := *snapshot.HTTP
	snapshot.HTTP = &http
	snapshot.HTTP.URL = "https://example.com/draft"
	snapshot.HTTP.Headers = []KV{{Name: "X-Draft", Value: "copy"}}
	if _, err := p.NewFolder("", "Target"); err != nil {
		t.Fatal(err)
	}
	copy, err := p.SaveRequestAs(&snapshot, "target", "Copy")
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.SaveRequestAs(&snapshot, "target", "Copy")
	if err != nil {
		t.Fatal(err)
	}
	if copy.Request.ID == original.Request.ID || copy.Request.ID == second.Request.ID || copy.RelPath == second.RelPath {
		t.Fatal("Save As must use unique identity/path")
	}
	if copy.RelPath != "collections/target/copy.request.yaml" || copy.Request.HTTP.URL != snapshot.HTTP.URL {
		t.Fatalf("wrong snapshot: %+v", copy)
	}
	snapshot.HTTP.Headers[0].Value = "changed"
	if copy.Request.HTTP.Headers[0].Value != "copy" {
		t.Fatal("copy aliases source")
	}
	after, _, _ := p.Store.Read(original.RelPath)
	if !bytes.Equal(before, after) {
		t.Fatal("Save As overwrote source")
	}
	if _, err := p.SaveRequestAs(&snapshot, "../escape", "Bad"); err == nil {
		t.Fatal("accepted traversal")
	}
	if _, err := p.SaveRequestAs(&snapshot, "", " "); err == nil {
		t.Fatal("accepted empty name")
	}
}
