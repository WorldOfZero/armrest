package jellyfin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeServer is a Jellyfin server with one Moonfin session on a Shield
// that plays an episode, and one session elsewhere.
func fakeServer(t *testing.T) (*httptest.Server, *[]string) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		if !strings.Contains(r.Header.Get("Authorization"), `Token="k"`) {
			http.Error(w, "no", 401)
			return
		}
		switch {
		case r.URL.Path == "/Sessions":
			w.Write([]byte(`[
			 {"Id":"s-phone","DeviceName":"Pixel","Client":"Jellyfin Android","NowPlayingItem":{"Id":"x","Name":"Other","Type":"Movie"}},
			 {"Id":"s-tv","DeviceName":"SHIELD Android TV","Client":"Moonfin",
			  "NowPlayingItem":{"Id":"ep1","Name":"The Gift","Type":"Episode","SeriesName":"Severance","SeriesId":"ser","SeriesPrimaryImageTag":"st",
			   "ParentIndexNumber":1,"IndexNumber":3,"RunTimeTicks":30000000000,"ImageTags":{}},
			  "PlayState":{"PositionTicks":6000000000,"IsPaused":false}}]`))
		case r.URL.Path == "/Items/ser/Images/Primary":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("JPEG"))
		case strings.HasPrefix(r.URL.Path, "/Sessions/s-tv/Playing/Seek") && r.Method == "POST":
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func TestWatcher(t *testing.T) {
	srv, seen := fakeServer(t)
	w := New(srv.URL+"/", "k", "shield", t.Logf)
	changed := make(chan struct{}, 4)
	w.Watch(func() { changed <- struct{}{} })
	w.poll(context.Background())
	select {
	case <-changed:
	case <-time.After(time.Second):
		t.Fatal("no change")
	}
	n := w.Now()
	if n == nil || n.Title != "Severance" || n.Subtitle != "s1 e3 · The Gift" || !n.Playing || n.Position != 600 || n.Duration != 3000 {
		t.Fatalf("now = %+v", n)
	}
	if n.Art != "/art/jellyfin/ser/st" {
		t.Errorf("art = %q, want the series poster", n.Art)
	}
	// A second read with the clock moved is no change.
	w.poll(context.Background())
	select {
	case <-changed:
		t.Error("a change without a change")
	default:
	}
	ct, b, err := w.Image(context.Background(), "ser/st")
	if err != nil || ct != "image/jpeg" || string(b) != "JPEG" {
		t.Errorf("image = %q %q %v", ct, b, err)
	}
	if _, _, err := w.Image(context.Background(), "../x"); err == nil {
		t.Error("a bad path gave an image")
	}
	if err := w.Seek(context.Background(), 61.5); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range *seen {
		if s == "POST /Sessions/s-tv/Playing/Seek?SeekPositionTicks=615000000" {
			found = true
		}
	}
	if !found {
		t.Errorf("no seek in %v", *seen)
	}
}

// TestNoMatch: a session of another device is not ours.
func TestNoMatch(t *testing.T) {
	srv, _ := fakeServer(t)
	w := New(srv.URL, "k", "living room tv", nil)
	w.poll(context.Background())
	if n := w.Now(); n != nil {
		t.Errorf("now = %+v, want nil", n)
	}
}
