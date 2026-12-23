package backend

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchRemoteArtistImageUsesUserAgentAndDecodesImage(t *testing.T) {
	var imageData bytes.Buffer
	if err := jpeg.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}

	userAgent := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgent <- r.UserAgent()
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(imageData.Bytes())
	}))
	defer server.Close()

	manager := &ImageManager{serverFetchSema: make(chan any, maxConcurrentServerFetches)}
	img, err := manager.fetchRemoteArtistImage(server.URL)
	if err != nil {
		t.Fatalf("fetchRemoteArtistImage() error = %v", err)
	}
	if img.Bounds() != image.Rect(0, 0, 3, 2) {
		t.Errorf("image bounds = %v, want %v", img.Bounds(), image.Rect(0, 0, 3, 2))
	}
	if got := <-userAgent; !strings.Contains(got, "Supersonic") {
		t.Errorf("User-Agent = %q, want it to identify Supersonic", got)
	}
}

func TestFetchRemoteArtistImageRejectsNon2xxResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("temporarily unavailable"))
	}))
	defer server.Close()

	manager := &ImageManager{serverFetchSema: make(chan any, maxConcurrentServerFetches)}
	img, err := manager.fetchRemoteArtistImage(server.URL)
	if err == nil {
		t.Fatal("fetchRemoteArtistImage() error = nil, want a non-2xx status error")
	}
	if img != nil {
		t.Errorf("fetchRemoteArtistImage() image = %v, want nil", img)
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("fetchRemoteArtistImage() error = %v, want it to include status 503", err)
	}
}
