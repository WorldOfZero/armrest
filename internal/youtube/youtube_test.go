package youtube

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestThumb: the thumbnail of the video with the same title and channel,
// found once; no thumbnail for a video of another channel.
func TestThumb(t *testing.T) {
	searches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		searches++
		if r.Header.Get("X-Goog-Api-Key") != "k" || r.URL.Query().Has("key") {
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

// TestFailedSearch: a failed search keeps the key out of the error, and
// the finder does not search again before retryAfter.
func TestFailedSearch(t *testing.T) {
	var logs []string
	f := New("secret-key", func(format string, a ...any) { logs = append(logs, fmt.Sprintf(format, a...)) })
	f.base = "http://127.0.0.1:1" // nothing listens
	done := make(chan struct{}, 4)
	f.Thumb("A video", "A channel", func() { done <- struct{}{} })
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatal("no search")
	}
	if len(logs) != 1 || strings.Contains(logs[0], "secret-key") {
		t.Fatalf("logs = %q", logs)
	}
	if u, ok := f.Thumb("A video", "A channel", func() { done <- struct{}{} }); !ok || u != "" {
		t.Errorf("after a failure: %q %v, want no search", u, ok)
	}
	select {
	case <-done:
		t.Error("searched again before retryAfter")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestSameChannel(t *testing.T) {
	for _, c := range []struct {
		result, reported string
		want             bool
	}{
		{"Jessie Gender", "Jessie Gender and Jessie Gender After Dark", true},
		{"Jessie Gender After Dark", "Jessie Gender and Jessie Gender After Dark", true},
		{"Lindsay Ellis", "lindsay  ellis", true},
		{"Someone Else", "Lindsay Ellis", false},
		{"Jessie", "Jessie Gender and Jessie Gender After Dark", false},
		{"Anyone", "", true},
	} {
		if got := sameChannel(c.result, c.reported); got != c.want {
			t.Errorf("sameChannel(%q, %q) = %v, want %v", c.result, c.reported, got, c.want)
		}
	}
}

// TestSearchSource: the search source gives videos with their ids, and
// Play opens the link of the video.
func TestSearchSource(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "k" || r.URL.Query().Get("q") != "lofi" {
			http.Error(w, "no", 403)
			return
		}
		w.Write([]byte(`{"items":[{"id":{"videoId":"abcDEF12345"},"snippet":{"title":"Lofi &amp; rain","channelTitle":"Chill","thumbnails":{"high":{"url":"https://i.ytimg.com/vi/abcDEF12345/hqdefault.jpg"}}}},
		  {"id":{"videoId":"bad id!"},"snippet":{"title":"Bad"}}]}`))
	}))
	defer srv.Close()
	f := New("k", t.Logf)
	f.base = srv.URL
	rs, err := f.Search(context.Background(), "lofi")
	if err != nil || len(rs) != 1 || rs[0].ID != "abcDEF12345" || rs[0].Title != "Lofi & rain" || rs[0].Subtitle != "Chill" || rs[0].Kind != "video" {
		t.Fatalf("search: %v %+v", err, rs)
	}
	var opened string
	if err := f.Play(context.Background(), rs[0].ID, func(_ context.Context, target string) error { opened = target; return nil }); err != nil {
		t.Fatal(err)
	}
	if opened != "https://www.youtube.com/watch?v=abcDEF12345" {
		t.Errorf("opened %q", opened)
	}
	if f.Play(context.Background(), "x/../y", func(context.Context, string) error { return nil }) == nil {
		t.Error("a bad id plays")
	}
}
