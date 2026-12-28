// Package lyrics finds the lyrics of a track in LRCLIB (lrclib.net), an
// open database of lyrics with the time of each line. It needs no key.
package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Line is one line of synced lyrics, at T seconds from the start.
type Line struct {
	T    float64 `json:"t"`
	Text string  `json:"text"`
}

// Lyrics are the lyrics of a track: Synced when LRCLIB has the times of the
// lines, else Plain. Found is false when LRCLIB has no lyrics.
type Lyrics struct {
	Found        bool   `json:"found"`
	Instrumental bool   `json:"instrumental,omitempty"`
	Synced       []Line `json:"synced,omitempty"`
	Plain        string `json:"plain,omitempty"`
}

// Finder finds lyrics and keeps them.
type Finder struct {
	base string // the API, for tests
	http *http.Client

	mu    sync.Mutex
	known map[string]Lyrics
	order []string // the keys, oldest first
}

// keep is the number of tracks that the Finder keeps.
const keep = 200

// New returns a Finder.
func New() *Finder {
	return &Finder{base: "https://lrclib.net/api", http: &http.Client{Timeout: 8 * time.Second}, known: map[string]Lyrics{}}
}

// record is a track of LRCLIB.
type record struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

// Get returns the lyrics of the track. duration is in seconds, or 0 when
// not known. A track with no lyrics is not an error: Found is false.
func (f *Finder) Get(ctx context.Context, track, artist, album string, duration float64) (Lyrics, error) {
	track, artist = strings.TrimSpace(track), strings.TrimSpace(artist)
	if track == "" {
		return Lyrics{}, errors.New("lyrics: no track")
	}
	k := strings.ToLower(track + "\x00" + artist + "\x00" + album + "\x00" + strconv.Itoa(int(duration)))
	f.mu.Lock()
	l, ok := f.known[k]
	f.mu.Unlock()
	if ok {
		return l, nil
	}

	var r *record
	// The exact track first: LRCLIB matches the duration within 2 s.
	if artist != "" && duration > 0 {
		q := url.Values{"track_name": {track}, "artist_name": {artist}, "duration": {strconv.Itoa(int(math.Round(duration)))}}
		if album != "" {
			q.Set("album_name", album)
		}
		var one record
		found, err := f.call(ctx, "/get?"+q.Encode(), &one)
		if err != nil {
			return Lyrics{}, err
		}
		if found {
			r = &one
		}
	}
	// Else a search: the first result of a close duration, with synced
	// lyrics first.
	if r == nil {
		q := url.Values{"track_name": {track}}
		if artist != "" {
			q.Set("artist_name", artist)
		}
		var list []record
		if _, err := f.call(ctx, "/search?"+q.Encode(), &list); err != nil {
			return Lyrics{}, err
		}
		r = pick(list, duration)
	}

	l = Lyrics{}
	if r != nil {
		l.Found = true
		l.Instrumental = r.Instrumental
		l.Synced = ParseLRC(r.SyncedLyrics)
		if len(l.Synced) == 0 {
			l.Plain = strings.TrimSpace(r.PlainLyrics)
		}
	}
	f.mu.Lock()
	if _, ok := f.known[k]; !ok {
		f.known[k] = l
		f.order = append(f.order, k)
		if len(f.order) > keep {
			delete(f.known, f.order[0])
			f.order = f.order[1:]
		}
	}
	f.mu.Unlock()
	return l, nil
}

// call gets a path of the API into v. It returns false for 404.
func (f *Finder) call(ctx context.Context, path string, v any) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", f.base+path, nil)
	if err != nil {
		return false, err
	}
	// LRCLIB asks each client to tell its name.
	req.Header.Set("User-Agent", "Armrest")
	resp, err := f.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return false, fmt.Errorf("lyrics: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("lyrics: %s", resp.Status)
	}
	return true, json.NewDecoder(resp.Body).Decode(v)
}

// pick is the best record of a search: within 3 s of the duration (any,
// when the duration is not known), synced lyrics before plain ones.
func pick(list []record, duration float64) *record {
	var best *record
	for i := range list {
		r := &list[i]
		if duration > 0 && r.Duration > 0 && math.Abs(r.Duration-duration) > 3 {
			continue
		}
		if r.SyncedLyrics == "" && r.PlainLyrics == "" && !r.Instrumental {
			continue
		}
		if best == nil || (best.SyncedLyrics == "" && r.SyncedLyrics != "") {
			best = r
		}
	}
	return best
}

// lrcTime is a time tag of LRC, such as [01:02.34].
var lrcTime = regexp.MustCompile(`\[(\d+):(\d+(?:\.\d+)?)\]`)

// ParseLRC reads synced lyrics in the LRC form: lines such as
// "[01:02.34] text". A line can have more than one time tag. Tags such as
// [ar:...] are not lines.
func ParseLRC(s string) []Line {
	var out []Line
	for _, raw := range strings.Split(s, "\n") {
		tags := lrcTime.FindAllStringSubmatchIndex(raw, -1)
		if len(tags) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[tags[len(tags)-1][1]:])
		for _, t := range tags {
			m, _ := strconv.Atoi(raw[t[2]:t[3]])
			sec, _ := strconv.ParseFloat(raw[t[4]:t[5]], 64)
			out = append(out, Line{T: float64(m)*60 + sec, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}
