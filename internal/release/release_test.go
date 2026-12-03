package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionStrictSemVer(t *testing.T) {
	for input, want := range map[string]string{
		"1.2.3":                  "1.2.3",
		"v1.2.3-beta.1":          "1.2.3-beta.1",
		"v1.2.3-beta-test+build": "1.2.3-beta-test+build",
		"0.6.1+commit.abc":       "0.6.1+commit.abc",
	} {
		got, err := Version(input)
		if err != nil || got != want {
			t.Fatalf("Version(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"1.2", "01.2.3", "1.2.3-01", "1.2.3-", "1.2.3\n", "1.2.3/evil", "1.2.3;id", "--help"} {
		if _, err := Version(input); err == nil {
			t.Fatalf("Version(%q) unexpectedly succeeded", input)
		}
	}
}

func TestAssetNamesAndDebianOrdering(t *testing.T) {
	names, err := AssetNames("v1.2.3-beta-test+build-test", "linux/amd64")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"goto-1.2.3-beta-test+build-test-linux-amd64.tar.gz", "goto-desktop_1.2.3~beta-test+build-test_amd64.deb"}; strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("names = %v, want %v", names, want)
	}
	all, err := ExpectedAssets("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 12 || len(unique(all)) != 12 {
		t.Fatalf("expected 12 unique assets, got %d/%d: %v", len(all), len(unique(all)), all)
	}
	if _, err := AssetNames("1.2.3", "linux/386"); err == nil {
		t.Fatal("unsupported target was accepted")
	}
}

func TestUpdateProjectVersionAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mygo.json")
	original := map[string]any{"name": "GoTo", "version": "0.1.0", "out": "bin/release", "nested": map[string]any{"keep": true}}
	data, _ := json.MarshalIndent(original, "", "  ")
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
	previous, updated, err := UpdateProjectVersion(path, "v0.2.0-beta.1")
	if err != nil {
		t.Fatal(err)
	}
	if previous != "0.1.0" || updated != "0.2.0-beta.1" {
		t.Fatalf("update = %s -> %s", previous, updated)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("file mode changed: info=%v err=%v", info, err)
	}
	var got map[string]any
	if err := json.Unmarshal(mustRead(t, path), &got); err != nil {
		t.Fatal(err)
	}
	if got["version"] != "0.2.0-beta.1" || got["out"] != "bin/release" || got["nested"].(map[string]any)["keep"] != true {
		t.Fatalf("unknown fields were not preserved: %#v", got)
	}
	if want := strings.Replace(string(data), `"version": "0.1.0"`, `"version": "0.2.0-beta.1"`, 1); string(mustRead(t, path)) != want {
		t.Fatalf("update changed formatting outside the version value:\n%s\nwant:\n%s", mustRead(t, path), want)
	}
	before := mustRead(t, path)
	if _, _, err := UpdateProjectVersion(path, "01.2.3"); err == nil {
		t.Fatal("invalid version was accepted")
	}
	if string(mustRead(t, path)) != string(before) {
		t.Fatal("failed update changed mygo.json")
	}
}

func TestVerifyAndChecksum(t *testing.T) {
	output := t.TempDir()
	names, err := ExpectedAssets("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(output, name), []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := VerifyAndChecksum(output, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 12 {
		t.Fatalf("verified %d assets", len(got))
	}
	checksums := string(mustRead(t, filepath.Join(output, "SHA256SUMS")))
	if lines := strings.Split(strings.TrimSpace(checksums), "\n"); len(lines) != 12 || !strings.HasPrefix(lines[0], "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  ") {
		t.Fatalf("unexpected checksums: %q", checksums)
	}
	if err := os.WriteFile(filepath.Join(output, names[0]), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyAndChecksum(output, "1.2.3"); err == nil {
		t.Fatal("empty asset was accepted")
	}
	if err := os.WriteFile(filepath.Join(output, names[0]), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(output, "extra.exe"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyAndChecksum(output, "1.2.3"); err == nil {
		t.Fatal("extra asset was accepted")
	}
}

func TestResolveVersionChecksReleaseTag(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "mygo.json"), []byte(`{"version":"0.6.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELEASE_TAG", "v0.6.1")
	if got, err := ResolveVersion(root, ""); err != nil || got != "0.6.1" {
		t.Fatalf("matching tag: %q %v", got, err)
	}
	t.Setenv("RELEASE_TAG", "v9.9.9")
	if _, err := ResolveVersion(root, ""); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched tag error = %v", err)
	}
}

func TestArchiveCreators(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "payload")
	if err := os.MkdirAll(filepath.Join(base, "GoTo.app", "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "GoTo.app", "Contents", "run"), []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	tarPath := filepath.Join(dir, "app.tar.gz")
	if err := createTarGz(tarPath, base, []string{"GoTo.app"}); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	archive := tar.NewReader(gz)
	found := false
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Name == "GoTo.app/Contents/run" {
			found = true
			if header.Mode&0o111 == 0 {
				t.Fatal("executable mode was not preserved")
			}
		}
	}
	file.Close()
	if !found {
		t.Fatal("tar did not contain app executable")
	}

	zipPath := filepath.Join(dir, "win.zip")
	if err := createZip(zipPath, base, []string{"GoTo.app/Contents/run"}); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if len(reader.File) != 1 || reader.File[0].Name != "GoTo.app/Contents/run" {
		t.Fatalf("unexpected zip entries: %+v", reader.File)
	}
}

func TestReleaseMetadataHasNoNodeDependencyOrHardcodedMacVersion(t *testing.T) {
	root := repoRoot(t)
	checks := []string{
		"README.md",
		"docs/releasing.md",
		".github/workflows/release.yml",
	}
	for _, rel := range checks {
		data := string(mustRead(t, filepath.Join(root, rel)))
		for _, forbidden := range []string{"setup-node", "node scripts/", "node --test", "release.mjs", "version.mjs", "Node.js"} {
			if strings.Contains(data, forbidden) {
				t.Fatalf("%s still references %q", rel, forbidden)
			}
		}
	}
	macApp := string(mustRead(t, filepath.Join(root, "scripts/make-macos-app.sh")))
	if !strings.Contains(macApp, "CFBundleShortVersionString</key> <string>${VERSION}</string>") || !strings.Contains(macApp, "mygo.json") {
		t.Fatal("macOS development bundle no longer derives its version from mygo.json")
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func unique(values []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func TestChecksumsAreDeterministic(t *testing.T) {
	output := t.TempDir()
	names := []string{"second", "first"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(output, name), []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := WriteChecksums(output, names); err != nil {
		t.Fatal(err)
	}
	first := mustRead(t, filepath.Join(output, "SHA256SUMS"))
	if err := WriteChecksums(output, []string{names[1], names[0]}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, mustRead(t, filepath.Join(output, "SHA256SUMS"))) {
		t.Fatal("checksums changed with input order")
	}
}
