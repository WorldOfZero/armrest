// Package youtube finds the thumbnail of a YouTube video from its title
// and channel. YouTube on the Shield tells Cast the title and the channel
// of the video, but not its id or a picture, so a search of the YouTube
// Data API finds the video. It shows a thumbnail only for a video of the
// same title and channel: no picture is better than a wrong one.
package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Finder finds and keeps thumbnails.
type Finder struct {
	key  string
	base string // the API, for tests
	http *http.Client
	logf func(string, ...any)

	mu      sync.Mutex
	known   map[string]string // title and channel -> thumbnail, or "" for no match
	pending map[string]bool
}

// New returns a finder with an API key of the YouTube Data API v3.
func New(key string, logf func(string, ...any)) *Finder {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Finder{
		key: key, base: "https://www.googleapis.com/youtube/v3", logf: logf,
		http:  &http.Client{Timeout: 5 * time.Second},
		known: map[string]string{}, pending: map[string]bool{},
	}
}

// Thumb returns the thumbnail of the video, and true when it is known; ""
// with true is a video with no match. When it is not known, Thumb starts a
// search and calls done after it.
func (f *Finder) Thumb(title, channel string, done func()) (string, bool) {
	if f == nil || title == "" {
		return "", true
	}
	k := norm(title) + "\x00" + norm(channel)
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.known[k]; ok {
		return u, true
	}
	if !f.pending[k] {
		f.pending[k] = true
		go func() {
			u, err := f.search(title, channel)
			if err != nil {
				f.logf("youtube: %q: %v", title, err)
			}
			f.mu.Lock()
			delete(f.pending, k)
			if err == nil {
				f.known[k] = u
			}
			f.mu.Unlock()
			if done != nil {
				done()
			}
		}()
	}
	return "", false
}

func (f *Finder) search(title, channel string) (string, error) {
	q := url.Values{
		"part": {"snippet"}, "type": {"video"}, "maxResults": {"5"},
		"q": {strings.TrimSpace(title + " " + channel)}, "key": {f.key},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", f.base+"/search?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("search: %s", resp.Status)
	}
	var r struct {
		Items []struct {
			Snippet struct {
				Title        string `json:"title"`
				ChannelTitle string `json:"channelTitle"`
				Thumbnails   map[string]struct {
					URL string `json:"url"`
				} `json:"thumbnails"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", err
	}
	for _, it := range r.Items {
		sn := it.Snippet
		if norm(html.UnescapeString(sn.Title)) != norm(title) {
			continue
		}
		if channel != "" && norm(html.UnescapeString(sn.ChannelTitle)) != norm(channel) {
			continue
		}
		for _, size := range []string{"high", "medium", "default"} {
			if t, ok := sn.Thumbnails[size]; ok && strings.HasPrefix(t.URL, "https://") {
				return t.URL, nil
			}
		}
	}
	return "", nil
}

// norm is s in lower case with the spaces made one.
func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
