package core

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ValidateDisabledAutoHeaders permits suppression of client-generated fields, never explicit
// header rows. Host is mandatory; removing it would yield an invalid request.
func ValidateDisabledAutoHeaders(names []string) error {
	for _, name := range names {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "user-agent", "accept-encoding", "content-length", "content-type":
		default:
			return configErrorf("automatic header %q cannot be disabled (Host is required)", name)
		}
	}
	return nil
}

func AutoHeaderDisabled(names []string, key string) bool {
	for _, name := range names {
		if strings.EqualFold(strings.TrimSpace(name), key) {
			return true
		}
	}
	return false
}

func addAutomaticEncoding(headers [][2]string, disabled []string, decompress bool) [][2]string {
	if decompress && !AutoHeaderDisabled(disabled, "Accept-Encoding") && !hasHeaderKey(headers, "Accept-Encoding") {
		return append(headers, [2]string{"Accept-Encoding", "gzip, deflate"})
	}
	return headers
}

// Apply after explicit headers on every hop. An empty header suppresses
// net/http's implicit UA without sending an empty field on the wire. Encoding
// also needs DisableCompression on the transport (Execute owns that setting).
func applyAutomaticHeaderPolicy(req *http.Request, disabled []string) error {
	if err := ValidateDisabledAutoHeaders(disabled); err != nil {
		return err
	}
	for _, name := range []string{"User-Agent", "Accept-Encoding"} {
		if AutoHeaderDisabled(disabled, name) {
			if _, explicit := req.Header[http.CanonicalHeaderKey(name)]; !explicit {
				req.Header[http.CanonicalHeaderKey(name)] = nil
			}
		}
	}
	if AutoHeaderDisabled(disabled, "Content-Length") && !hasHeaderKeyFromHTTP(req.Header, "Content-Length") {
		if req.Body == nil || req.Body == http.NoBody {
			// net/http otherwise synthesizes Content-Length: 0 for empty POST/PUT.
			switch req.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch:
				req.Body = io.NopCloser(strings.NewReader(""))
				req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("")), nil }
			}
		}
		if req.Body != nil && req.Body != http.NoBody {
			req.ContentLength = -1
		}
	}
	return nil
}
func hasHeaderKeyFromHTTP(headers http.Header, key string) bool {
	_, ok := headers[http.CanonicalHeaderKey(key)]
	return ok
}

// AutomaticHeaders lists transport defaults from a fully encoded plan. It does
// not resolve secrets again and never includes user-provided/auth header values.
func AutomaticHeaders(plan *Plan, disableDecompress bool) [][2]string {
	if plan == nil {
		return nil
	}
	out := [][2]string{}
	// Host is displayed by the desktop from the resolved URL.
	if plan.HasBody {
		out = append(out, [2]string{"Content-Length", fmt.Sprint(len(plan.Body))})
	}
	if !disableDecompress && !hasHeaderKey(plan.Headers, "Accept-Encoding") {
		out = append(out, [2]string{"Accept-Encoding", "gzip, deflate"})
	}
	if !hasHeaderKey(plan.Headers, "User-Agent") {
		out = append(out, [2]string{"User-Agent", "Go-http-client/1.1"})
	}
	return out
}

// Body metadata is automatic only when not explicitly supplied. Suppression
// skips inference, never a user header (including a custom media type).
func plannedBodyContentType(headers [][2]string, body *EncodedBody, disabled []string) [][2]string {
	if body.HasBody && body.ContentType != "" && !AutoHeaderDisabled(disabled, "Content-Type") {
		return applyBodyContentType(headers, body.ContentType, body.ForceContentType)
	}
	return headers
}
