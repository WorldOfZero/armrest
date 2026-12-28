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

// TestSearchAndPlay: a search finds films and shows; a show plays its
// next episode from where it stopped on the session of the client; when
// the client is closed, Play opens it and waits for its session.
func TestSearchAndPlay(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	open := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		isOpen := open
		mu.Unlock()
		switch {
		case r.URL.Path == "/Items":
			if r.URL.Query().Get("searchTerm") != "sev" {
				t.Errorf("search %q", r.URL.RawQuery)
			}
			w.Write([]byte(`{"Items":[{"Id":"ser","Name":"Severance","Type":"Series","ProductionYear":2022,"ImageTags":{"Primary":"t1"}},
			  {"Id":"m1","Name":"Seven","Type":"Movie","ProductionYear":1995,"ImageTags":{}}]}`))
		case r.URL.Path == "/Sessions" && r.Method == "GET":
			if !isOpen {
				w.Write([]byte(`[{"Id":"s-phone","DeviceName":"Pixel","Client":"Jellyfin Android","SupportsRemoteControl":true}]`))
				return
			}
			w.Write([]byte(`[{"Id":"s-tv","DeviceName":"SHIELD Android TV","Client":"Moonfin","UserId":"u1","SupportsRemoteControl":true}]`))
		case r.URL.Path == "/Shows/NextUp":
			w.Write([]byte(`{"Items":[{"Id":"ep4","Name":"Half Loop","Type":"Episode"}]}`))
		case r.URL.Path == "/Users/u1/Items/ep4":
			w.Write([]byte(`{"Id":"ep4","UserData":{"PlaybackPositionTicks":1200000000}}`))
		case r.URL.Path == "/Sessions/s-tv/Playing" && r.Method == "POST":
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	w := New(srv.URL, "k", "shield", t.Logf)

	rs, err := w.Search(context.Background(), "sev")
	if err != nil || len(rs) != 2 {
		t.Fatalf("search: %v %+v", err, rs)
	}
	if rs[0].ID != "Series/ser" || rs[0].Subtitle != "show · 2022" || rs[0].Art != "/art/jellyfin/ser/t1" || rs[1].Kind != "film" || rs[1].Art != "" {
		t.Errorf("results = %+v", rs)
	}

	openWait = 5 * time.Second
	opened := 0
	err = w.Play(context.Background(), rs[0].ID, func(_ context.Context, target string) error {
		mu.Lock()
		opened++
		open = true
		mu.Unlock()
		if target != "" {
			t.Errorf("target %q, want the app", target)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if opened != 1 {
		t.Errorf("opened %d times", opened)
	}
	last := seen[len(seen)-1]
	if !strings.HasPrefix(last, "POST /Sessions/s-tv/Playing?") || !strings.Contains(last, "itemIds=ep4") || !strings.Contains(last, "startPositionTicks=1200000000") || !strings.Contains(last, "playCommand=PlayNow") {
		t.Errorf("play = %s", last)
	}
}
