package legal

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestEmbeddedNoticesMatchDistributedFiles(t *testing.T) {
	for name, embedded := range map[string]string{"LICENSE": License, "NOTICE": Notice} {
		root, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(root, []byte(embedded)) {
			t.Fatalf("embedded %s differs from distributed notice", name)
		}
	}
	for _, required := range []string{"https://github.com/Ericwyn/goto", "https://github.com/Flyinsky2004/GoRequest", "GNU Affero General Public License", "WITHOUT ANY WARRANTY", "2026-12-01"} {
		if !strings.Contains(Notice, required) {
			t.Errorf("notice missing %s", required)
		}
	}
}
