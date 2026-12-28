package lyrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseLRC(t *testing.T) {
	got := ParseLRC("[ar:Someone]\n[00:12.50] first line\n[00:20.00][01:30.25] chorus\n\n[00:15.00]\n")
	want := []Line{{12.5, "first line"}, {15, ""}, {20, "chorus"}, {90.25, "chorus"}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %v, want %v", i, got[i], want[i])
		}
	}
}

// TestGet: the exact track first; a search when it is not found; each
// track asked once.
func TestGet(t *testing.T) {
	calls := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls[r.URL.Path]++
		if r.Header.Get("User-Agent") != "Armrest" {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/get":
			if q.Get("track_name") == "Known" && q.Get("duration") == "200" {
				w.Write([]byte(`{"trackName":"Known","duration":200,"syncedLyrics":"[00:01.00] hello\n[00:03.00] world","plainLyrics":"hello\nworld"}`))
				return
			}
			http.NotFound(w, r)
		case "/search":
			w.Write([]byte(`[
				{"trackName":"Other","duration":100,"plainLyrics":"too short"},
				{"trackName":"Other","duration":181,"plainLyrics":"plain only"},
				{"trackName":"Other","duration":179,"syncedLyrics":"[00:02.00] synced"}]`))
		}
	}))
	defer srv.Close()
	f := New()
	f.base = srv.URL
	ctx := context.Background()

	l, err := f.Get(ctx, "Known", "Artist", "Album", 200.4)
	if err != nil || !l.Found || len(l.Synced) != 2 || l.Synced[1].Text != "world" || l.Plain != "" {
		t.Fatalf("known = %+v, %v", l, err)
	}
	f.Get(ctx, "Known", "Artist", "Album", 200.4)
	if calls["/get"] != 1 {
		t.Errorf("get calls = %d, want 1 (kept)", calls["/get"])
	}

	l, err = f.Get(ctx, "Other", "Artist", "", 180)
	if err != nil || !l.Found || len(l.Synced) != 1 || l.Synced[0].Text != "synced" {
		t.Fatalf("searched = %+v, %v", l, err)
	}
	if calls["/search"] != 1 {
		t.Errorf("search calls = %d", calls["/search"])
	}

	l, err = f.Get(ctx, "Other", "Artist", "", 400)
	if err != nil || l.Found {
		t.Errorf("no match = %+v, %v", l, err)
	}
}
