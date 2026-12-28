package roon

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// browseTree is the search of the fake Core: each item key opens a level.
var browseTree = map[string][]map[string]any{
	"root": {{"title": "Artists", "item_key": "a", "hint": "list"}, {"title": "Albums", "item_key": "b", "hint": "list"}, {"title": "Tracks", "item_key": "t", "hint": "list"}},
	"a":    {{"title": "The Band", "item_key": "a1", "hint": "list", "image_key": "imgA"}},
	"b":    {{"title": "First", "subtitle": "The Band", "item_key": "b1", "hint": "list", "image_key": "imgB"}, {"title": "Second", "subtitle": "The Band", "item_key": "b2", "hint": "list"}},
	"b2":   {{"title": "Play Album", "item_key": "b2p", "hint": "action_list"}, {"title": "Song Two", "item_key": "s2", "hint": "action_list"}},
	"b2p":  {{"title": "Play Now", "item_key": "pn-b2", "hint": "action"}, {"title": "Queue", "item_key": "q-b2", "hint": "action"}},
	"t":    {{"title": "Song", "subtitle": "The Band", "item_key": "t1", "hint": "action_list"}},
	"t1":   {{"title": "Play Now", "item_key": "pn-t1", "hint": "action"}},
}

func (f *fakeCore) browseReq(m *message, body map[string]any, ok func(any)) {
	if body["hierarchy"] != "search" || body["multi_session_key"] != searchKey {
		f.t.Errorf("browse: %v", body)
	}
	if m.name == "load" {
		lvl := f.levels[len(f.levels)-1]
		off, _ := body["offset"].(float64)
		n, _ := body["count"].(float64)
		items := browseTree[lvl]
		end := min(len(items), int(off)+int(n))
		if int(off) > end {
			off = float64(end)
		}
		ok(map[string]any{"items": items[int(off):end]})
		return
	}
	switch {
	case body["pop_all"] == true:
		f.levels = []string{"root"}
		f.requests = append(f.requests, fmt.Sprint("search ", body["input"]))
		ok(map[string]any{"action": "list"})
	case body["pop_levels"] != nil:
		f.levels = f.levels[:len(f.levels)-1]
		ok(map[string]any{"action": "list"})
	default:
		key, _ := body["item_key"].(string)
		if strings.HasPrefix(key, "pn-") {
			f.requests = append(f.requests, fmt.Sprint("play ", key, " in ", body["zone_or_output_id"]))
			ok(map[string]any{"action": "none"})
			return
		}
		if _, has := browseTree[key]; !has {
			ok(map[string]any{"action": "message", "message": "gone", "is_error": true})
			return
		}
		f.levels = append(f.levels, key)
		ok(map[string]any{"action": "list"})
	}
}

// TestSearch: a search reads the albums, artists and tracks of the search
// of Roon; Play runs the search again, finds the item, and follows Play
// Album and Play Now in the zone.
func TestSearch(t *testing.T) {
	f, z, _ := approvedZone(t)
	rs, err := z.Search(context.Background(), "band")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rs {
		got = append(got, r.Kind+":"+r.Title+":"+r.Subtitle+":"+r.Art)
	}
	want := "album:First:album · The Band:/art/roon/imgB album:Second:album · The Band: artist:The Band:artist:/art/roon/imgA track:Song:track · The Band:"
	if strings.Join(got, " ") != want {
		t.Errorf("results:\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	opened := 0
	open := func(context.Context, string) error { opened++; return nil }
	if err := z.Play(context.Background(), rs[1].ID, open); err != nil {
		t.Fatal(err)
	}
	if err := z.Play(context.Background(), rs[3].ID, open); err != nil {
		t.Fatal(err)
	}
	reqs := strings.Join(f.lastRequests(), "; ")
	if !strings.Contains(reqs, "play pn-b2 in 1601bb42") || !strings.Contains(reqs, "play pn-t1 in 1601bb42") || opened != 2 {
		t.Errorf("requests: %s (opened %d)", reqs, opened)
	}
}
