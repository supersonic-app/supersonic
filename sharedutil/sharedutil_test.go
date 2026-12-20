package sharedutil

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/supersonic-app/supersonic/backend/mediaprovider"
)

func Test_ReorderItems(t *testing.T) {
	tracks := []*mediaprovider.Track{
		{ID: "a"}, // 0
		{ID: "b"}, // 1
		{ID: "c"}, // 2
		{ID: "d"}, // 3
		{ID: "e"}, // 4
		{ID: "f"}, // 5
	}

	// test MoveToTop:
	idxToMove := []int{0, 2, 3, 5}
	want := []*mediaprovider.Track{
		{ID: "a"},
		{ID: "c"},
		{ID: "d"},
		{ID: "f"},
		{ID: "b"},
		{ID: "e"},
	}
	newTracks := ReorderItems(tracks, idxToMove, 0)
	if !tracklistsEqual(t, newTracks, want) {
		t.Error("ReorderTracks: MoveToTop order incorrect")
	}

	// test MoveToBottom:
	idxToMove = []int{0, 2, 5}
	want = []*mediaprovider.Track{
		{ID: "b"},
		{ID: "d"},
		{ID: "e"},
		{ID: "a"},
		{ID: "c"},
		{ID: "f"},
	}
	newTracks = ReorderItems(tracks, idxToMove, len(tracks))
	if !tracklistsEqual(t, newTracks, want) {
		t.Error("ReorderTracks: MoveToBottom order incorrect")
	}
}

func tracklistsEqual(t *testing.T, a, b []*mediaprovider.Track) bool {
	t.Helper()
	return slices.EqualFunc(a, b, func(a, b *mediaprovider.Track) bool {
		return a.ID == b.ID
	})
}

func Test_DownloadFileWithContext(t *testing.T) {
	t.Run("cancelled before headers", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cancel()
			<-r.Context().Done()
		}))
		defer srv.Close()

		dest := filepath.Join(t.TempDir(), "cancelled.mp3")
		ok, err := DownloadFileWithContext(ctx, srv.URL, dest)
		if ok || err != nil {
			t.Fatalf("got ok=%v err=%v, want ok=false err=nil", ok, err)
		}
		if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
			t.Fatalf("expected %s to not exist, stat err=%v", dest, statErr)
		}
	})

	t.Run("cancelled during body copy", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			cancel()
			<-r.Context().Done()
		}))
		defer srv.Close()

		dest := filepath.Join(t.TempDir(), "partial.mp3")
		ok, err := DownloadFileWithContext(ctx, srv.URL, dest)
		if ok || err != nil {
			t.Fatalf("got ok=%v err=%v, want ok=false err=nil", ok, err)
		}
		if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
			t.Fatalf("expected partial file %s to be removed, stat err=%v", dest, statErr)
		}
	})

	t.Run("success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("audio-bytes"))
		}))
		defer srv.Close()

		dest := filepath.Join(t.TempDir(), "ok.mp3")
		ok, err := DownloadFileWithContext(context.Background(), srv.URL, dest)
		if !ok || err != nil {
			t.Fatalf("got ok=%v err=%v, want ok=true err=nil", ok, err)
		}
		got, err := os.ReadFile(dest)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "audio-bytes" {
			t.Fatalf("got %q, want %q", got, "audio-bytes")
		}
	})
}
