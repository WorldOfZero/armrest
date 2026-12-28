// Package youtube finds the thumbnail of a YouTube video from its title
// and channel. YouTube on the Shield tells Cast the title and the channel
// of the video, but not its id or a picture, so a search of the YouTube
// Data API finds the video. It shows a thumbnail only for a video of the
// same title and channel: no picture is better than a wrong one.
package youtube

import (
	"context"
	"encoding/json"
	"errors"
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
	// failed is the time of the last failed search of a video: the finder
	// waits retryAfter before it searches again, so a broken network or a
	// spent quota does not search on each change of the state.
	failed map[string]time.Time
}

// retryAfter is the wait after a failed search.
var retryAfter = 10 * time.Minute

// New returns a finder with an API key of the YouTube Data API v3.
func New(key string, logf func(string, ...any)) *Finder {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Finder{
		key: key, base: "https://www.googleapis.com/youtube/v3", logf: logf,
		http:  &http.Client{Timeout: 5 * time.Second},
		known: map[string]string{}, pending: map[string]bool{}, failed: map[string]time.Time{},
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
	if t, ok := f.failed[k]; ok && time.Since(t) < retryAfter {
		return "", true
	}
	if !f.pending[k] {
		f.pending[k] = true
		go func() {
			u, err := f.search(title, channel)
			if err != nil {
				f.logf("youtube: %q: %v (next search in %s)", title, err, retryAfter)
			}
			f.mu.Lock()
			delete(f.pending, k)
			if err == nil {
				f.known[k] = u
				delete(f.failed, k)
			} else {
				f.failed[k] = time.Now()
			}
			f.mu.Unlock()
			if done != nil {
				done()
			}
		}()
	}
	return "", false
}

type snippet struct {
	Title        string `json:"title"`
	ChannelTitle string `json:"channelTitle"`
	Thumbnails   map[string]struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

type found struct {
	ID struct {
		VideoID string `json:"videoId"`
	} `json:"id"`
	Snippet snippet `json:"snippet"`
}

// thumb is the best https thumbnail of a result, or "".
func (sn snippet) thumb() string {
	for _, size := range []string{"high", "medium", "default"} {
		if t, ok := sn.Thumbnails[size]; ok && strings.HasPrefix(t.URL, "https://") {
			return t.URL
		}
	}
	return ""
}

// find runs a search of videos for q.
func (f *Finder) find(ctx context.Context, q string, max int) ([]found, error) {
	v := url.Values{"part": {"snippet"}, "type": {"video"}, "maxResults": {fmt.Sprint(max)}, "q": {q}}
	req, err := http.NewRequestWithContext(ctx, "GET", f.base+"/search?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// The key goes in a header, not in the URL, so it is in no log.
	req.Header.Set("X-Goog-Api-Key", f.key)
	resp, err := f.http.Do(req)
	if err != nil {
		// The error of the client has the URL: keep the query and any key
		// out of the log.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("search: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("search: %s", resp.Status)
	}
	var r struct {
		Items []found `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return r.Items, nil
}

func (f *Finder) search(title, channel string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	items, err := f.find(ctx, strings.TrimSpace(title+" "+channel), 5)
	if err != nil {
		return "", err
	}
	for _, it := range items {
		sn := it.Snippet
		if norm(html.UnescapeString(sn.Title)) != norm(title) {
			continue
		}
		if !sameChannel(html.UnescapeString(sn.ChannelTitle), channel) {
			continue
		}
		if t := sn.thumb(); t != "" {
			return t, nil
		}
	}
	return "", nil
}

// sameChannel tells that the channel of a result is the channel that the
// Shield reports. For a video of two channels, the Shield reports both,
// such as "A and A After Dark": the channel of the result is one of them.
func sameChannel(result, reported string) bool {
	r, c := norm(result), norm(reported)
	if c == "" || r == c {
		return true
	}
	return r != "" && (strings.HasPrefix(c, r+" and ") || strings.HasSuffix(c, " and "+r) || strings.HasPrefix(c, r+", ") || strings.Contains(c, ", "+r))
}

// norm is s in lower case with the spaces made one.
func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
