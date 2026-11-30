package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestAutomaticHeaderPolicyWireAndRedirect(t *testing.T) {
	for _, tracked := range []bool{false, true} {
		for _, custom := range []bool{false, true} {
			for _, disabled := range []bool{false, true} {
				t.Run(fmt.Sprintf("tracked%v/custom%v/disabled%v", tracked, custom, disabled), func(t *testing.T) {
					seen := 0
					srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						seen++
						body, _ := io.ReadAll(r.Body)
						if string(body) != "hello" {
							t.Errorf("body lost: %q", body)
						}
						if r.Host == "" {
							t.Error("required Host removed")
						}
						if disabled {
							if r.Header.Get("User-Agent") != "" || r.Header.Get("Accept-Encoding") != "" || r.ContentLength != -1 {
								t.Errorf("disabled defaults still sent: headers=%v length=%d", r.Header, r.ContentLength)
							}
							if len(r.TransferEncoding) == 0 || r.TransferEncoding[0] != "chunked" {
								t.Errorf("body not safely framed: %v", r.TransferEncoding)
							}
						} else {
							if r.Header.Get("User-Agent") == "" || r.Header.Get("Accept-Encoding") != "gzip, deflate" || r.ContentLength != 5 {
								t.Errorf("defaults changed: headers=%v length=%d", r.Header, r.ContentLength)
							}
						}
						if r.URL.Path == "/start" {
							w.Header().Set("Location", "/final")
							w.WriteHeader(307)
							return
						}
						w.WriteHeader(200)
					}))
					defer srv.Close()
					req := &Request{SchemaVersion: 1, ID: "auto", Name: "Auto", HTTP: &HTTPDef{Method: "POST", URL: srv.URL + "/start", Body: &Body{Type: "text", Value: bodyTextNode("hello")}}}
					if disabled {
						req.HTTP.DisabledAutoHeaders = []string{"Accept-Encoding", "User-Agent", "Content-Length"}
					}
					var plan *Plan
					var err error
					if tracked {
						plan, _, err = BuildTrackedPlan(req, nil, nil, nil, nil)
					} else {
						plan, err = BuildPlan(req, nil, nil, nil)
					}
					if err != nil {
						t.Fatal(err)
					}
					opts := ExecuteOptions{}
					if custom {
						opts.Client = &http.Client{}
					}
					result, err := ExecuteWithOptions(context.Background(), plan, opts)
					if err != nil {
						t.Fatal(err)
					}
					if result.Status != 200 || seen != 2 {
						t.Fatalf("redirect failed: seen=%d result=%+v", seen, result)
					}
				})
			}
		}
	}
}

func bodyTextNode(text string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
}

func TestAutomaticHeaderPolicyExplicitOverridesAndValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if r.Header.Get("User-Agent") != "Custom-UA" || r.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("explicit headers suppressed: %v", r.Header)
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	req := &Request{ID: "auto", Name: "Auto", SchemaVersion: 1, HTTP: &HTTPDef{Method: "GET", URL: srv.URL, DisabledAutoHeaders: []string{"User-Agent", "Accept-Encoding"}, Headers: []KV{{Name: "User-Agent", Value: "Custom-UA"}, {Name: "Accept-Encoding", Value: "identity"}}}}
	plan, err := BuildPlan(req, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	req.HTTP.DisabledAutoHeaders = []string{"Host"}
	if _, err := BuildPlan(req, nil, nil, nil); err == nil {
		t.Fatal("mandatory Host accepted as optional")
	}
	if _, _, err := BuildTrackedPlan(req, nil, nil, nil, nil); err == nil {
		t.Fatal("tracked builder accepted Host suppression")
	}
}

func TestAutomaticHeadersPersistAndGraphQL(t *testing.T) {
	p := newWorkspaceProject(t, "Auto headers")
	e, err := p.NewRequest("", "Defaults")
	if err != nil {
		t.Fatal(err)
	}
	req := *e.Request
	httpDef := *req.HTTP
	req.HTTP = &httpDef
	req.HTTP.DisabledAutoHeaders = []string{"User-Agent", "Content-Length"}
	if _, err := p.SaveRequestPreserving(e, &req, e.BaselineDigest); err != nil {
		t.Fatal(err)
	}
	loaded, err := OpenProject(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	saved := loaded.Requests[e.Request.ID].Request
	if !AutoHeaderDisabled(saved.HTTP.DisabledAutoHeaders, "user-agent") {
		t.Fatal("request preference lost on reopen")
	}
	derived := deriveGraphQLHTTPRequest(saved, "POST")
	if len(derived.HTTP.DisabledAutoHeaders) != 2 {
		t.Fatal("GraphQL HTTP derivation lost policy")
	}
	bytes, _, err := p.Store.Read(e.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bytes), "disabledAutoHeaders:") {
		t.Fatal("policy not stored in request")
	}
	red := NewRedactor().SanitizePlan(&Plan{DisabledAutoHeaders: []string{"User-Agent"}})
	if len(red.DisabledAutoHeaders) != 1 {
		t.Fatal("plan clone lost policy")
	}
}

func TestAutomaticContentLengthSuppressedForEmptyPost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if _, ok := r.Header["Content-Length"]; ok || r.ContentLength >= 0 {
			t.Errorf("empty POST kept Content-Length: headers=%v len=%d", r.Header, r.ContentLength)
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	plan := &Plan{Method: "POST", URL: srv.URL, DisabledAutoHeaders: []string{"Content-Length"}}
	if _, err := Execute(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAutomaticContentTypePolicyAndWire(t *testing.T) {
	for _, kind := range []string{BodyJSON, BodyXML, BodyText, BodyURLEncoded} {
		for _, tracked := range []bool{false, true} {
			for _, disabled := range []bool{false, true} {
				for _, explicit := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/tracked%v/disabled%v/explicit%v", kind, tracked, disabled, explicit), func(t *testing.T) {
						want := map[string]string{BodyJSON: "application/json", BodyXML: "application/xml", BodyText: "text/plain; charset=utf-8", BodyURLEncoded: "application/x-www-form-urlencoded"}[kind]
						if disabled {
							want = ""
						}
						if explicit {
							want = "application/custom"
						}
						srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							io.Copy(io.Discard, r.Body)
							if got := r.Header.Get("Content-Type"); got != want {
								t.Errorf("Content-Type=%q want %q", got, want)
							}
							if r.URL.Path == "/start" {
								w.Header().Set("Location", "/final")
								w.WriteHeader(307)
							}
						}))
						defer srv.Close()
						body := &Body{Type: kind, Value: bodyTextNode("hello")}
						if kind == BodyJSON {
							body.Value = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
						}
						if kind == BodyURLEncoded {
							body.Value = nil
						}
						req := &Request{ID: "ct", Name: "ct", SchemaVersion: 1, HTTP: &HTTPDef{Method: "POST", URL: srv.URL + "/start", Body: body}}
						if disabled {
							req.HTTP.DisabledAutoHeaders = []string{"Content-Type"}
						}
						if explicit {
							req.HTTP.Headers = []KV{{Name: "Content-Type", Value: "application/custom"}}
						}
						var plan *Plan
						var err error
						if tracked {
							plan, _, err = BuildTrackedPlan(req, nil, nil, nil, nil)
						} else {
							plan, err = BuildPlan(req, nil, nil, nil)
						}
						if err != nil {
							t.Fatal(err)
						}
						if _, err := Execute(context.Background(), plan, nil); err != nil {
							t.Fatal(err)
						}
					})
				}
			}
		}
	}
}

func TestGraphQLDerivedContentTypeDisabled(t *testing.T) {
	req := &Request{HTTP: &HTTPDef{DisabledAutoHeaders: []string{"Content-Type"}}}
	derived := deriveGraphQLHTTPRequest(req, "POST")
	for _, h := range derived.HTTP.Headers {
		if strings.EqualFold(h.Name, "Content-Type") && h.IsEnabled() {
			t.Fatal("GraphQL reinstated disabled Content-Type")
		}
	}
	req.HTTP.Headers = []KV{{Name: "Content-Type", Value: "application/custom"}}
	derived = deriveGraphQLHTTPRequest(req, "POST")
	for _, h := range derived.HTTP.Headers {
		if strings.EqualFold(h.Name, "Content-Type") && h.Value != "application/custom" {
			t.Fatal("explicit header modified")
		}
	}
}
