package docgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoToReadsOriginalURIReferences(t *testing.T) {
	for _, scheme := range []string{"goto", "gorequest"} {
		id, ok := ParseRefLink(scheme + "://request/users.list")
		if !ok || id != "users.list" || !IsValidRefShape(scheme+"://request/users.list") {
			t.Fatalf("lost %s references", scheme)
		}
	}
	if RefLinkPrefix != "goto://request/" {
		t.Fatal("new documents must use the GoTo URI")
	}
}

func TestGoToReplacesOriginalDerivedBlocksWithoutDuplicating(t *testing.T) {
	src := "<!-- gorequest:request id=\"missing.id\" -->\n<!-- gorequest:begin -->\nold generated text\n<!-- gorequest:end -->\n"
	exp, err := ExpandDoc(nil, src, CardOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(exp.Markdown, "old generated text") || !strings.Contains(exp.Markdown, BeginMarker) {
		t.Fatal("original block was not replaced")
	}
	if !ExpandedSourceHasRefs(src) {
		t.Fatal("original marker skipped by preview fast path")
	}
	file := filepath.Join(t.TempDir(), "old.md")
	if err := os.WriteFile(file, []byte("<!-- gorequest:generated -->\nlegacy\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !isDocgenFile(file) {
		t.Fatal("original generated ownership marker lost")
	}
}
