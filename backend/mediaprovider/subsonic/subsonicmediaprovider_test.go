package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/supersonic-app/go-subsonic/subsonic"
)

func TestDownloadTrackSlowerThanTimeout(t *testing.T) {
	const timeout = 200 * time.Millisecond

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/download" {
			_, _ = io.WriteString(w, "first half,")
			w.(http.Flusher).Flush()
		}
		time.Sleep(3 * timeout)
		_, _ = io.WriteString(w, "second half")
	}))
	defer server.Close()

	httpClient := server.Client() // trusts the certificate of the test server
	httpClient.Timeout = timeout
	provider := SubsonicMediaProvider(&subsonic.Client{
		Client:  httpClient,
		BaseUrl: server.URL,
	})

	reader, err := provider.DownloadTrack("1")
	if err != nil {
		t.Fatalf("DownloadTrack: %v", err)
	}
	defer reader.Close()
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Errorf("reading the track: %v", err)
	}
	if want := "first half,second half"; string(got) != want {
		t.Errorf("got track %q, want %q", got, want)
	}

	// all other requests must still give up on a server that doesn't respond
	if err := provider.RescanLibrary(); err == nil {
		t.Error("RescanLibrary: expected a timeout error")
	}
}
