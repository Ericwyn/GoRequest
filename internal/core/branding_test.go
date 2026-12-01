package core

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoToOpensOriginalProjectWithoutRenaming(t *testing.T) {
	root := t.TempDir()
	p, err := NewProject(root, "Original fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(p.Dir, filepath.Join(root, ".gorequest")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, filepath.Join(root, ".gorequest")} {
		got, err := OpenProject(path)
		if err != nil {
			t.Fatal(err)
		}
		if got.DirParent() != root || filepath.Base(got.Dir) != ".gorequest" {
			t.Fatalf("wrong original store: %s", got.Dir)
		}
	}
	if !HasProject(root) {
		t.Fatal("original store must block new project creation")
	}
	if _, err := CreateProjectInPlace(root); err == nil {
		t.Fatal("overwrote original project")
	}
	if _, err := NewProject(root, "must not replace"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".goto")); !os.IsNotExist(err) {
		t.Fatal("created a duplicate GoTo store")
	}
}

func TestGoToDeviceDirectoryKeepsOriginalData(t *testing.T) {
	base := t.TempDir()
	if got := UserDataDirectory(base); got != filepath.Join(base, "GoTo") {
		t.Fatal(got)
	}
	if err := os.Mkdir(filepath.Join(base, "GoRequest"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := UserDataDirectory(base); got != filepath.Join(base, "GoRequest") {
		t.Fatal(got)
	}
	if err := os.Mkdir(filepath.Join(base, "GoTo"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := UserDataDirectory(base); got != filepath.Join(base, "GoTo") {
		t.Fatal(got)
	}
}

func TestGoToReadsOriginalRequestLinks(t *testing.T) {
	p, err := NewProject(t.TempDir(), "Links")
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.NewRequest("", "Example")
	if err != nil {
		t.Fatal(err)
	}
	for _, scheme := range []string{"goto", "gorequest"} {
		got, err := p.ResolveDocLink("docs/readme.md", scheme+"://request/"+r.Request.ID)
		if err != nil || got.Kind != LinkDocRef {
			t.Fatalf("%s link failed: %+v %v", scheme, got, err)
		}
	}
}

func TestGoToReadsOriginalPortableBundlesAndRejectsAliasCollisions(t *testing.T) {
	p, err := NewProject(t.TempDir(), "Portable")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.NewRequest("", "Example"); err != nil {
		t.Fatal(err)
	}
	data, _, _, err := ExportPortableBundle(p, PortableExportOptions{Scope: ScopeProject})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, mixed := range []bool{false, true} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for _, zf := range zr.File {
			r, err := zf.Open()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
			name := strings.Replace(zf.Name, ".goto/", ".gorequest/", 1)
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write(body); err != nil {
				t.Fatal(err)
			}
			if mixed && strings.HasPrefix(zf.Name, ".goto/") {
				w, err = zw.Create(zf.Name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = w.Write(body); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if mixed {
			if _, err := extractAndValidatePortableZip(buf.Bytes(), ArchiveLimits{}); err == nil {
				t.Fatal("ambiguous alias collision accepted")
			}
		} else {
			got, _, err := ImportPortableProjectToDir(t.TempDir(), buf.Bytes(), ArchiveLimits{})
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Requests) != len(p.Requests) {
				t.Fatal("original bundle lost requests")
			}
		}
	}
}
