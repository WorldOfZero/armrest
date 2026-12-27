package youtube

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestThumb: the thumbnail of the video with the same title and channel,
// found once; no thumbnail for a video of another channel.
func TestThumb(t *testing.T) {
	searches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		searches++
		if r.URL.Query().Get("key") != "k" {
			http.Error(w, "no key", 403)
			return
		}
		w.Write([]byte(`{"items":[
			{"snippet":{"title":"Why everyone is (still) Big Mad about Harry Potter","channelTitle":"Someone Else","thumbnails":{"high":{"url":"https://i.ytimg.com/vi/wrong/hqdefault.jpg"}}}},
			{"snippet":{"title":"Why everyone is (still) Big Mad about Harry Potter","channelTitle":"Lindsay Ellis","thumbnails":{"high":{"url":"https://i.ytimg.com/vi/right/hqdefault.jpg"}}}}]}`))
	}))
	defer srv.Close()
	f := New("k", t.Logf)
	f.base = srv.URL
	done := make(chan struct{}, 4)
	if _, ok := f.Thumb("Why everyone is (still) Big Mad about Harry Potter", "Lindsay Ellis", func() { done <- struct{}{} }); ok {
		t.Fatal("known before the search")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("no search")
	}
	u, ok := f.Thumb("why everyone is (still) big mad about harry potter", "lindsay ellis", nil)
	if !ok || u != "https://i.ytimg.com/vi/right/hqdefault.jpg" {
		t.Errorf("thumb = %q %v", u, ok)
	}
	f.Thumb("Why everyone is (still) Big Mad about Harry Potter", "Nobody", func() { done <- struct{}{} })
	<-done
	if u, ok := f.Thumb("Why everyone is (still) Big Mad about Harry Potter", "Nobody", nil); !ok || u != "" {
		t.Errorf("thumb for another channel = %q %v, want none", u, ok)
	}
	if searches != 2 {
		t.Errorf("searches = %d, want 2", searches)
	}
}
