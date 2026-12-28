// Package jellyfin reads what plays on a Jellyfin client, such as Moonfin
// on the Shield, from the Sessions API of the server: the title, the
// position, and the art. Cast gives little for these apps. The art comes
// through the Armrest server (/art/jellyfin/), as the Jellyfin server can
// be plain http and needs the key.
package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

// Every is how often the watcher reads the sessions.
var Every = 2 * time.Second

// Watcher follows the session of one client.
type Watcher struct {
	base, key, match string
	http             *http.Client
	logf             func(string, ...any)

	mu      sync.Mutex
	now     *device.NowPlaying
	session string // the id of the session that plays
	subs    []func()
	errLog  string
}

// New returns a watcher of the server at base (http://host:8096) with an
// API key. match is a part of the device name or the client name of the
// session, such as "SHIELD" or "Moonfin"; empty matches any session.
func New(base, key, match string, logf func(string, ...any)) *Watcher {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Watcher{base: strings.TrimRight(base, "/"), key: key, match: strings.ToLower(match),
		http: &http.Client{Timeout: 5 * time.Second}, logf: logf}
}

// Watch calls f after each change of what plays.
func (w *Watcher) Watch(f func()) {
	w.mu.Lock()
	w.subs = append(w.subs, f)
	w.mu.Unlock()
}

// Now returns what plays on the client, or nil.
func (w *Watcher) Now() *device.NowPlaying {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.now == nil {
		return nil
	}
	n := *w.now
	return &n
}

// Run reads the sessions until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		w.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type session struct {
	ID         string `json:"Id"`
	DeviceName string `json:"DeviceName"`
	Client     string `json:"Client"`
	UserID     string `json:"UserId"`
	// SupportsRemoteControl: the session can take a play command.
	SupportsRemoteControl bool `json:"SupportsRemoteControl"`
	NowPlayingItem        *struct {
		ID                    string            `json:"Id"`
		Name                  string            `json:"Name"`
		Type                  string            `json:"Type"`
		SeriesName            string            `json:"SeriesName"`
		SeriesID              string            `json:"SeriesId"`
		SeriesPrimaryImageTag string            `json:"SeriesPrimaryImageTag"`
		ParentIndexNumber     int               `json:"ParentIndexNumber"`
		IndexNumber           int               `json:"IndexNumber"`
		ProductionYear        int               `json:"ProductionYear"`
		RunTimeTicks          int64             `json:"RunTimeTicks"`
		ImageTags             map[string]string `json:"ImageTags"`
		Artists               []string          `json:"Artists"`
		Album                 string            `json:"Album"`
		AlbumID               string            `json:"AlbumId"`
		AlbumPrimaryImageTag  string            `json:"AlbumPrimaryImageTag"`
	} `json:"NowPlayingItem"`
	PlayState struct {
		PositionTicks int64 `json:"PositionTicks"`
		IsPaused      bool  `json:"IsPaused"`
	} `json:"PlayState"`
}

func (w *Watcher) poll(ctx context.Context) {
	var ss []session
	err := w.get(ctx, "/Sessions?ActiveWithinSeconds=120", &ss)
	if err != nil {
		w.mu.Lock()
		first := w.errLog != err.Error()
		w.errLog = err.Error()
		w.mu.Unlock()
		if first {
			w.logf("jellyfin: %v", err)
		}
		return
	}
	var now *device.NowPlaying
	id := ""
	for _, s := range ss {
		if s.NowPlayingItem == nil || !w.matches(s) {
			continue
		}
		now, id = nowOf(s), s.ID
		break
	}
	w.mu.Lock()
	w.errLog = ""
	changed := !same(w.now, now)
	w.now, w.session = now, id
	subs := append([]func(){}, w.subs...)
	w.mu.Unlock()
	if changed {
		for _, f := range subs {
			f()
		}
	}
}

func (w *Watcher) matches(s session) bool {
	if w.match == "" {
		return true
	}
	return strings.Contains(strings.ToLower(s.DeviceName), w.match) || strings.Contains(strings.ToLower(s.Client), w.match)
}

// nowOf is what plays in the session: an episode shows its series and
// "s1 e3 · name"; a film its name and year; a track its name and artists.
func nowOf(s session) *device.NowPlaying {
	it := s.NowPlayingItem
	n := &device.NowPlaying{
		Title:    it.Name,
		Playing:  !s.PlayState.IsPaused,
		Position: float64(s.PlayState.PositionTicks) / 1e7,
		Duration: float64(it.RunTimeTicks) / 1e7,
		Since:    time.Now(),
	}
	switch it.Type {
	case "Episode":
		if it.SeriesName != "" {
			n.Title = it.SeriesName
			ep := it.Name
			if it.ParentIndexNumber > 0 && it.IndexNumber > 0 {
				ep = fmt.Sprintf("s%d e%d · %s", it.ParentIndexNumber, it.IndexNumber, it.Name)
			}
			n.Subtitle = ep
		}
	case "Audio":
		n.Subtitle = strings.Join(it.Artists, ", ")
	default:
		if it.ProductionYear > 0 {
			n.Subtitle = fmt.Sprint(it.ProductionYear)
		}
	}
	// The art: the image of the item, else of its series or album.
	switch {
	case it.ImageTags["Primary"] != "":
		n.Art = ArtPath(it.ID, it.ImageTags["Primary"])
	case it.SeriesID != "" && it.SeriesPrimaryImageTag != "":
		n.Art = ArtPath(it.SeriesID, it.SeriesPrimaryImageTag)
	case it.AlbumID != "" && it.AlbumPrimaryImageTag != "":
		n.Art = ArtPath(it.AlbumID, it.AlbumPrimaryImageTag)
	}
	return n
}

// same tells whether two states show the same, without the clock.
func same(a, b *device.NowPlaying) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Title != b.Title || a.Subtitle != b.Subtitle || a.Art != b.Art || a.Playing != b.Playing || a.Duration != b.Duration {
		return false
	}
	// A position that moves with the clock is no change.
	want := a.Position
	if a.Playing {
		want += b.Since.Sub(a.Since).Seconds()
	}
	d := b.Position - want
	return d > -3 && d < 3
}

// ArtPath is the path on the Armrest server of an image of an item.
func ArtPath(item, tag string) string {
	return "/art/jellyfin/" + url.PathEscape(item) + "/" + url.PathEscape(tag)
}

// Image returns the image of the art path rest: "<item>/<tag>".
func (w *Watcher) Image(ctx context.Context, rest string) (string, []byte, error) {
	item, tag, ok := strings.Cut(rest, "/")
	if !ok || item == "" || item == "." || item == ".." || strings.ContainsAny(item, "/?#") {
		return "", nil, fmt.Errorf("jellyfin: bad image path %q", rest)
	}
	q := url.Values{"maxHeight": {"600"}, "quality": {"85"}, "tag": {tag}}
	req, err := w.req(ctx, "GET", "/Items/"+url.PathEscape(item)+"/Images/Primary?"+q.Encode(), nil)
	if err != nil {
		return "", nil, err
	}
	resp, err := w.http.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", nil, fmt.Errorf("jellyfin: image: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.Header.Get("Content-Type"), b, err
}

// Playing tells whether a session of the client plays now.
func (w *Watcher) Playing() bool { return w.Now() != nil }

// Seek moves the session that plays to seconds from the start.
func (w *Watcher) Seek(ctx context.Context, seconds float64) error {
	w.mu.Lock()
	id := w.session
	w.mu.Unlock()
	if id == "" {
		return fmt.Errorf("jellyfin: nothing plays")
	}
	q := url.Values{"SeekPositionTicks": {fmt.Sprint(int64(seconds * 1e7))}}
	req, err := w.req(ctx, "POST", "/Sessions/"+url.PathEscape(id)+"/Playing/Seek?"+q.Encode(), bytes.NewReader(nil))
	if err != nil {
		return err
	}
	resp, err := w.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("jellyfin: seek: %s", resp.Status)
	}
	return nil
}

func (w *Watcher) req(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, w.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", `MediaBrowser Client="Armrest", Device="Armrest", DeviceId="armrest", Version="1", Token="`+w.key+`"`)
	return req, nil
}

func (w *Watcher) get(ctx context.Context, path string, v any) error {
	req, err := w.req(ctx, "GET", path, nil)
	if err != nil {
		return err
	}
	resp, err := w.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s", path, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
