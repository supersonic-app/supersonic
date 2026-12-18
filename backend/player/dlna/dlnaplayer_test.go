package dlna

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// TestHandleRequestUsesConfiguredTransport verifies that the local proxy
// fetches upstream media using the transport supplied by the server's media
// provider, rather than a bare default client. That is what makes DLNA
// casting work with servers that require a client certificate, a custom CA,
// or SkipSSLVerify.
func TestHandleRequestUsesConfiguredTransport(t *testing.T) {
	var used bool
	var upstreamReq *http.Request
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		used = true
		upstreamReq = req
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"audio/mpeg"}},
			Body:       io.NopCloser(strings.NewReader("audio")),
			Request:    req,
		}, nil
	})

	p := &DLNAPlayer{transport: transport}
	key := p.addURLToProxy("https://media.example/stream")
	req := httptest.NewRequest(http.MethodGet, "/"+key, nil)
	rec := httptest.NewRecorder()

	p.handleRequest(rec, req)

	if !used {
		t.Fatal("proxy did not use the configured transport")
	}
	if upstreamReq == nil || upstreamReq.URL.String() != "https://media.example/stream" {
		t.Fatalf("unexpected upstream request: %v", upstreamReq)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	if got := rec.Body.String(); got != "audio" {
		t.Fatalf("unexpected body: %q", got)
	}
}
