package core

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func gzipResponseBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCompressedResponsePreviewAndOriginal(t *testing.T) {
	text := []byte(`{"message":"hello","ok":true}`)
	binary := []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10, 0, 255}
	gz := gzipResponseBytes(t, text)
	var deflated, stacked bytes.Buffer
	zw := zlib.NewWriter(&deflated)
	zw.Write(text)
	zw.Close()
	fw, _ := flate.NewWriter(&stacked, flate.DefaultCompression)
	fw.Write(gz)
	fw.Close()
	for _, tc := range []struct {
		name, ct, ce string
		wire, want   []byte
		binary       bool
	}{
		{"http-gzip", "application/json", "gzip", gz, text, false},
		{"baidu-html", "text/html", "gzip", gzipResponseBytes(t, []byte("<!DOCTYPE html><html><body>Baidu fixture</body></html>")), []byte("<!DOCTYPE html><html><body>Baidu fixture</body></html>"), false},
		{"gzip-file", "application/gzip", "", gz, text, false},
		{"x-gzip-file", "application/x-gzip", "", gz, text, false},
		{"missing-encoding", "text/html", "", gz, text, false},
		{"mislabelled-encoded", "application/gzip", "gzip", gz, text, false},
		{"deflate", "application/json", "deflate", deflated.Bytes(), text, false},
		{"stacked", "application/json", "gzip, deflate", stacked.Bytes(), text, false},
		{"compressed-binary", "image/png", "gzip", gzipResponseBytes(t, binary), binary, true},
		{"binary-gzip-file", "application/gzip", "", gzipResponseBytes(t, binary), binary, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.ct)
				if tc.ce != "" {
					w.Header().Set("Content-Encoding", tc.ce)
				}
				w.Write(tc.wire)
			}))
			defer server.Close()
			res, err := ExecuteWithOptions(context.Background(), &Plan{Method: "GET", URL: server.URL}, ExecuteOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if !res.Decompressed || res.DecodeError != "" || !bytes.Equal(res.Body, tc.want) || !bytes.Equal(res.OriginalBody, tc.wire) || res.IsBinary != tc.binary {
				t.Fatalf("unexpected decode: %+v", res)
			}
			if res.TransferSize != int64(len(tc.wire)) || res.BodySize != int64(len(tc.want)) {
				t.Fatal("wire/body sizes incorrect")
			}
			data, err := json.Marshal(res)
			if err != nil || bytes.Contains(data, []byte("OriginalBody")) {
				t.Fatal("original data must never enter serialized reports")
			}
			red := NewRedactor()
			red.RegisterSecret("hello")
			safe := red.SanitizeExecResult(res)
			if len(safe.OriginalBody) != 0 || bytes.Contains(safe.Body, []byte("hello")) || !bytes.Equal(res.OriginalBody, tc.wire) {
				t.Fatal("sanitizing leaked/mutated raw data")
			}
		})
	}
}

func TestCompressedResponseLimitsAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name, ce                                      string
		wire                                          []byte
		cap                                           int64
		decodeError, decoded, truncated, rawTruncated bool
	}{
		{"corrupt", "gzip", []byte("not gzip"), 1024, true, false, false, false},
		{"unsupported", "br", []byte{1, 2, 3, 4}, 1024, true, false, false, false},
		{"bad-checksum", "gzip", func() []byte { b := gzipResponseBytes(t, []byte("hello")); b[len(b)-1] ^= 255; return b }(), 1024, true, false, false, false},
		{"decoded-limit", "gzip", gzipResponseBytes(t, bytes.Repeat([]byte("A"), 8192)), 128, false, true, true, false},
		{"wire-limit", "gzip", bytes.Repeat([]byte("garbage"), 12000), 32, true, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Encoding", tc.ce)
				w.Write(tc.wire)
			}))
			defer server.Close()
			res, err := ExecuteWithOptions(context.Background(), &Plan{Method: "GET", URL: server.URL}, ExecuteOptions{MaxResponseBytes: tc.cap})
			if err != nil || res == nil {
				t.Fatalf("lost downloadable response: %v", err)
			}
			if (res.DecodeError != "") != tc.decodeError || res.Decompressed != tc.decoded || res.Truncated != tc.truncated || res.OriginalTruncated != tc.rawTruncated {
				t.Fatalf("wrong fallback state: %+v", res)
			}
			if int64(len(res.Body)) > tc.cap || int64(len(res.OriginalBody)) > tc.cap*2+(64<<10) {
				t.Fatal("size bound exceeded")
			}
			if tc.decodeError && !res.IsBinary {
				t.Fatal("failed compressed data must not be shown as text")
			}
			if !tc.rawTruncated && !bytes.Equal(res.OriginalBody, tc.wire) {
				t.Fatal("original data not byte exact")
			}
		})
	}
}

func TestCompressionDisabledAndBodylessResponses(t *testing.T) {
	gz := gzipResponseBytes(t, []byte("hello"))
	for _, tc := range []struct {
		method  string
		status  int
		disable bool
	}{{"GET", 200, true}, {"HEAD", 200, false}, {"GET", 204, false}, {"GET", 304, false}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(tc.status)
			w.Write(gz)
		}))
		res, err := ExecuteWithOptions(context.Background(), &Plan{Method: tc.method, URL: server.URL}, ExecuteOptions{DisableAutoDecompress: tc.disable})
		server.Close()
		if err != nil || res == nil || res.Decompressed || res.DecodeError != "" {
			t.Fatalf("bodyless/disabled decode: %+v %v", res, err)
		}
		if tc.disable && !bytes.Equal(res.Body, gz) {
			t.Fatal("disabled decompression changed body")
		}
	}
}

func TestLiveBaiduCompressedResponse(t *testing.T) {
	if os.Getenv("GOTO_LIVE_BAIDU") != "1" {
		t.Skip("set GOTO_LIVE_BAIDU=1 for explicit external verification")
	}
	res, err := ExecuteWithOptions(context.Background(), &Plan{Method: "GET", URL: "https://www.baidu.com"}, ExecuteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || res.IsBinary || res.DecodeError != "" || !strings.Contains(strings.ToLower(string(res.Body)), "<html") {
		t.Fatalf("Baidu not readable: %+v", res)
	}
	if res.ContentEncoding == "gzip" {
		r, err := gzip.NewReader(bytes.NewReader(res.OriginalBody))
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil || !bytes.Equal(b, res.Body) {
			t.Fatal("Baidu original download does not match decoded preview")
		}
	}
	t.Logf("status=%d type=%s encoding=%s binary=%v decoded=%v wire=%d body=%d original=%d", res.Status, res.ContentType, res.ContentEncoding, res.IsBinary, res.Decompressed, res.TransferSize, res.BodySize, len(res.OriginalBody))
}

func TestCompressedOriginalWithClientAndDisabledAutoHeader(t *testing.T) {
	wire := gzipResponseBytes(t, []byte("<html>server ignores identity</html>"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(wire)
	}))
	defer server.Close()
	for _, disable := range []bool{false, true} {
		plan := &Plan{Method: "GET", URL: server.URL}
		if disable {
			plan.DisabledAutoHeaders = []string{"Accept-Encoding"}
		}
		res, err := ExecuteWithOptions(context.Background(), plan, ExecuteOptions{Client: server.Client()})
		if err != nil || !res.Decompressed || !bytes.Equal(res.OriginalBody, wire) {
			t.Fatalf("client decoded before original capture: %+v %v", res, err)
		}
	}
}
