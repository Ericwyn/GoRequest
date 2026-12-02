package desktop

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func compressedPreviewFixture(t *testing.T) (*App, *Tab, []byte) {
	t.Helper()
	text := []byte("<!DOCTYPE html><html><body><h1>Decoded gzip response</h1></body></html>")
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write(text)
	w.Close()
	wire := append([]byte(nil), b.Bytes()...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(wire)
	}))
	defer server.Close()
	res, err := core.ExecuteWithOptions(context.Background(), &core.Plan{Method: "GET", URL: server.URL}, core.ExecuteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	a, ps := openTestProject(t, "Compressed response")
	tab := openRequestTabs(t, ps, "Gzip HTML")[0]
	tab.Resp = res
	tab.respVersion++
	return a, tab, wire
}

func TestCompressedResponseUISaveChoicesAndExactBytes(t *testing.T) {
	a, tab, wire := compressedPreviewFixture(t)
	tt := ui.NewTester(a.View, 1400, 900)
	tt.Advance(time.Second)
	if tab.Resp.IsBinary || !tab.Resp.Decompressed {
		t.Fatal("gzip HTML not decoded")
	}
	if tt.HasText(a.networkMsg().BinaryPayloadTitle) {
		t.Fatal("decoded HTML shown as binary")
	}
	if err := tt.Click(a.msg().SaveResponse); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, label := range []string{a.msg().SaveDecodedResponse, a.msg().SaveOriginalResponse} {
		if !tt.HasText(label) {
			t.Fatalf("missing %q", label)
		}
	}
	original := originalResponseForSave(tab.Resp)
	if original == nil || defaultSaveFilename(original) != "response.html.gz" {
		t.Fatalf("original name: %+v", original)
	}
	dest := filepath.Join(t.TempDir(), "original.gz")
	if err := saveResponseToPath(original, true, dest); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(saved, wire) {
		t.Fatal("original save is not byte exact")
	}
	decoded := filepath.Join(t.TempDir(), "decoded.html")
	if err := saveResponseToPath(tab.Resp, true, decoded); err != nil {
		t.Fatal(err)
	}
	saved, _ = os.ReadFile(decoded)
	if !bytes.Equal(saved, tab.Resp.Body) {
		t.Fatal("decoded save changed body")
	}
}

func TestCompressedResponseDecodeWarningStillHasOriginal(t *testing.T) {
	a, tab, _ := compressedPreviewFixture(t)
	tab.Resp = &core.ExecResult{Status: 200, Proto: "HTTP/1.1", Body: []byte("bad gzip"), OriginalBody: []byte("bad gzip"), OriginalFilename: "response.gz", DecodeError: "gzip: invalid header", IsBinary: true, ContentEncoding: "gzip"}
	tab.respVersion++
	tt := ui.NewTester(a.View, 1400, 900)
	tt.Advance(time.Second)
	if !tt.HasText(a.msg().ResponseDecodeFailed) || !tt.HasText(a.networkMsg().BinaryPayloadTitle) {
		t.Fatal("decode fallback/warning missing")
	}
	if err := tt.Click(a.msg().SaveResponse); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(a.msg().SaveOriginalResponse) {
		t.Fatal("original download unavailable after decode error")
	}
}

func TestCompressedResponsePreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT for native renders")
	}
	for _, dark := range []bool{false, true} {
		a, _, _ := compressedPreviewFixture(t)
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		if dark {
			a.mgr.cfg.cfg.Appearance = "Dark"
		}
		tt := ui.NewTester(a.View, 1400, 900)
		tt.Advance(time.Second)
		if err := tt.Click(a.msg().SaveResponse); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("gzip-response-dark%v.png", dark))
	}
}

func TestCompressedResponseSaveMenuResponsive(t *testing.T) {
	for _, size := range [][2]int{{1400, 900}, {800, 640}} {
		for _, zoom := range []float32{1, 2} {
			a, tab, _ := compressedPreviewFixture(t)
			a.mgr.cfg.cfg.InterfaceScale = zoom
			a.mgr.cfg.cfg.InterfaceFontSize = 20
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetZoom(zoom)
				a.applyTheme(c)
				a.responseView(c, c.Theme(), tab)
			}, size[0], size[1])
			tt.Advance(time.Second)
			rect, ok := tt.Find(a.msg().SaveResponse)
			if !ok || rect.X < 0 || rect.X+rect.W > float32(size[0])+.5 {
				t.Fatalf("save menu clipped size=%v zoom=%g rect=%+v", size, zoom, rect)
			}
			if err := tt.Click(a.msg().SaveResponse); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasText(a.msg().SaveOriginalResponse) || !tab.Resp.Decompressed {
				t.Fatal("missing original menu")
			}
		}
	}
}

func TestCompressedFallbackOmittedFromRedactedHistory(t *testing.T) {
	a, ps, store := newHistoryTestApp(t)
	a.mgr.cfg.setHistorySaveSnapshots(true)
	a.mgr.cfg.setHistorySaveBodies(true)
	tab := openRequestTabs(t, ps, "Unsupported encoding")[0]
	raw := []byte("encoded-local-response-secret")
	res := &core.ExecResult{Status: 200, Body: raw, OriginalBody: raw, DecodeError: "unsupported encoding", IsBinary: true, BodySize: int64(len(raw))}
	plan := &core.Plan{Method: "GET", URL: "https://example.com", Network: &core.ExecuteOptions{}}
	red := core.NewRedactor()
	red.RegisterSecret("encoded-local-response-secret")
	a.recordHistory(tab, plan, red, res)
	records := store.load(historyKey(ps))
	if len(records) != 1 {
		t.Fatal("history metadata not retained")
	}
	if records[0].Response != nil && records[0].Response.Body != "" {
		t.Fatal("opaque compressed bytes entered redacted history")
	}

}
