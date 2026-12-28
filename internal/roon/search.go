package roon

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/runewake2/armrest/internal/search"
)

// The Zone is also the search source of Roon: artists, albums, tracks and
// playlists of the library and of the streaming services of Roon, through
// the browse API (hierarchy "search").
var _ search.Source = (*Zone)(nil)

// searchKey is the browse session of search: its levels are its own, so a
// search does not move the browse of a Roon app.
const searchKey = "armrest-search"

type bItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	ImageKey string `json:"image_key"`
	ItemKey  string `json:"item_key"`
	Hint     string `json:"hint"`
}

type bResult struct {
	Action  string `json:"action"`
	Message string `json:"message"`
	IsError bool   `json:"is_error"`
}

func (z *Zone) browse(ctx context.Context, body map[string]any) (bResult, error) {
	body["hierarchy"] = "search"
	body["multi_session_key"] = searchKey
	var r bResult
	err := z.do(ctx, svcBrowse+"/browse", body, &r)
	if err == nil && r.IsError {
		err = fmt.Errorf("roon: %s", r.Message)
	}
	return r, err
}

func (z *Zone) load(ctx context.Context, offset, count int) ([]bItem, error) {
	var r struct {
		Items []bItem `json:"items"`
	}
	err := z.do(ctx, svcBrowse+"/load", map[string]any{"hierarchy": "search", "multi_session_key": searchKey, "offset": offset, "count": count}, &r)
	return r.Items, err
}

// categories are the lists of a search that the page shows, with the kind
// of their items and how many of each.
var categories = []struct {
	title, kind string
	n           int
}{{"Albums", "album", 3}, {"Artists", "artist", 2}, {"Tracks", "track", 3}, {"Playlists", "playlist", 2}}

// Search finds artists, albums, tracks and playlists for q.
func (z *Zone) Search(ctx context.Context, q string) ([]search.Result, error) {
	z.bmu.Lock()
	defer z.bmu.Unlock()
	top, err := z.searchTop(ctx, q)
	if err != nil {
		return nil, err
	}
	var out []search.Result
	for _, c := range categories {
		key := findTitle(top, c.title)
		if key == "" {
			continue
		}
		if _, err := z.browse(ctx, map[string]any{"item_key": key}); err != nil {
			return out, err
		}
		items, err := z.load(ctx, 0, c.n)
		if err != nil {
			return out, err
		}
		for i, it := range items {
			r := search.Result{Title: it.Title, Kind: c.kind, Subtitle: c.kind}
			if sub := plainLinks(it.Subtitle); sub != "" {
				r.Subtitle += " · " + sub
			}
			if it.ImageKey != "" {
				r.Art = ArtPath(it.ImageKey)
			}
			r.ID = url.Values{"q": {q}, "c": {c.title}, "i": {strconv.Itoa(i)}, "t": {it.Title}}.Encode()
			out = append(out, r)
		}
		if _, err := z.browse(ctx, map[string]any{"pop_levels": 1}); err != nil {
			return out, err
		}
	}
	return out, nil
}

// searchTop runs the search, and loads its first level: the lists.
func (z *Zone) searchTop(ctx context.Context, q string) ([]bItem, error) {
	if _, err := z.browse(ctx, map[string]any{"pop_all": true, "input": q}); err != nil {
		return nil, err
	}
	return z.load(ctx, 0, 20)
}

// links are the links of the browse API in a subtitle: [[<id>|<name>]],
// such as "[[16702046|Sistek]] / [[11581022|Tudor]]".
var links = regexp.MustCompile(`\[\[[0-9]+\|([^\]]*)\]\]`)

// plainLinks keeps the names of the links of s.
func plainLinks(s string) string { return links.ReplaceAllString(s, "$1") }

func findTitle(items []bItem, title string) string {
	for _, it := range items {
		if it.Title == title && it.ItemKey != "" {
			return it.ItemKey
		}
	}
	return ""
}

// Play plays a result in the zone of the room. The item keys of Roon last
// only while the browse stays at their level, so Play runs the search
// again and finds the same item, then follows its play action: "Play
// Album", "Play Artist" or a track, then "Play Now".
func (z *Zone) Play(ctx context.Context, id string, open search.Opener) error {
	v, err := url.ParseQuery(id)
	i, ierr := strconv.Atoi(v.Get("i"))
	if err != nil || ierr != nil || v.Get("q") == "" || v.Get("c") == "" {
		return fmt.Errorf("roon: bad result %q", id)
	}
	if err := open(ctx, ""); err != nil {
		return err
	}
	_, t, err := z.current()
	if err != nil {
		return err
	}
	z.bmu.Lock()
	defer z.bmu.Unlock()
	top, err := z.searchTop(ctx, v.Get("q"))
	if err != nil {
		return err
	}
	key := findTitle(top, v.Get("c"))
	if key == "" {
		return fmt.Errorf("roon: %s are gone from the search", strings.ToLower(v.Get("c")))
	}
	if _, err := z.browse(ctx, map[string]any{"item_key": key}); err != nil {
		return err
	}
	items, err := z.load(ctx, i, 1)
	if err != nil {
		return err
	}
	if len(items) == 0 || items[0].Title != v.Get("t") {
		return fmt.Errorf("roon: %q is gone from the search", v.Get("t"))
	}
	key = items[0].ItemKey
	for depth := 0; depth < 5; depth++ {
		r, err := z.browse(ctx, map[string]any{"item_key": key, "zone_or_output_id": t.ZoneID})
		if err != nil {
			return err
		}
		if r.Action != "list" {
			return nil // the action ran
		}
		items, err := z.load(ctx, 0, 20)
		if err != nil {
			return err
		}
		if key = playKey(items); key == "" {
			return fmt.Errorf("roon: no way to play %q", v.Get("t"))
		}
	}
	return fmt.Errorf("roon: no way to play %q", v.Get("t"))
}

// playKey is the item to follow in a level, on the way to play: the action
// "Play Now", else the first list of actions (such as "Play Album", or a
// track).
func playKey(items []bItem) string {
	for _, it := range items {
		if it.Hint == "action" && it.Title == "Play Now" {
			return it.ItemKey
		}
	}
	for _, it := range items {
		if it.Hint == "action_list" {
			return it.ItemKey
		}
	}
	for _, it := range items {
		if it.Hint == "action" {
			return it.ItemKey
		}
	}
	return ""
}
