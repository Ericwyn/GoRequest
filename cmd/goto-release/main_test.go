package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseReleaseOptions(t *testing.T) {
	opts, err := parseOptions("build", []string{"--platform", "linux/amd64", "--version", "v1.2.3", "--output", "out"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.platform != "linux/amd64" || opts.version != "v1.2.3" || opts.output != "out" {
		t.Fatalf("options = %+v", opts)
	}
	for _, args := range [][]string{
		{"--platform", "linux/amd64", "--platform", "linux/arm64"},
		{"--unknown", "value"},
		{"--version"},
		{"--version", "v1.2.3", "extra"},
	} {
		if _, err := parseOptions("build", args); err == nil {
			t.Fatalf("invalid options accepted: %v", args)
		}
	}
	if _, err := parseOptions("verify", []string{"--platform", "linux/amd64"}); err == nil {
		t.Fatal("verify unexpectedly accepted --platform")
	}
}

func TestVersionCommandReadsAndUpdatesSingleSource(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "mygo.json")
	if err := os.WriteFile(path, []byte(`{"name":"GoTo","version":"0.6.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runVersion(root, nil, &out); err != nil || strings.TrimSpace(out.String()) != "0.6.1" {
		t.Fatalf("version output = %q, err=%v", out.String(), err)
	}
	out.Reset()
	if err := runVersion(root, []string{"v0.6.2"}, &out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"0.6.2"`) || !strings.Contains(out.String(), "0.6.1 -> 0.6.2") {
		t.Fatalf("update failed: file=%s output=%q", data, out.String())
	}
	out.Reset()
	if err := runVersion(root, []string{"01.2.3"}, &out); err == nil {
		t.Fatal("invalid version was accepted")
	}
}
