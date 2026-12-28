package search

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"
)

type src struct {
	items  []Result
	err    error
	wait   time.Duration
	calls  int
	played string
	mu     sync.Mutex
}

func (s *src) Search(ctx context.Context, q string) ([]Result, error) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	select {
	case <-time.After(s.wait):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return s.items, s.err
}

func (s *src) Play(ctx context.Context, id string, open Opener) error {
	s.played = id
	return open(ctx, "link:"+id)
}

// TestSearch: each source answers on its own; a slow source does not hold
// back a fast one; a source that is off, or that fails, says so; ids get
// the prefix of their source; and an answer is cached.
func TestSearch(t *testing.T) {
	fast := &src{items: []Result{{ID: "1", Title: "One"}}}
	slow := &src{items: []Result{{ID: "a", Title: "A"}}, wait: 80 * time.Millisecond}
	bad := &src{err: errors.New("down")}
	short := &src{items: []Result{{ID: "x"}}}
	e := New(Entry{ID: "fast", Label: "watch", Src: fast}, Entry{ID: "slow", Label: "music", Src: slow},
		Entry{ID: "bad", Label: "bad", Src: bad}, Entry{ID: "off", Label: "youtube", Off: "no key"},
		Entry{ID: "short", Label: "short", Src: short, MinLen: 4})
	var mu sync.Mutex
	var order []string
	got := map[string]Group{}
	e.Search(context.Background(), "abc", func(g Group) {
		mu.Lock()
		order = append(order, g.Source)
		got[g.Source] = g
		mu.Unlock()
	})
	if order[len(order)-1] != "slow" {
		t.Errorf("order = %v, want slow last", order)
	}
	if g := got["fast"]; len(g.Items) != 1 || g.Items[0].ID != "fast:1" {
		t.Errorf("fast = %+v", g)
	}
	if got["off"].Error != "no key" || got["bad"].Error != "did not answer" {
		t.Errorf("off = %+v, bad = %+v", got["off"], got["bad"])
	}
	if g := got["short"]; len(g.Items) != 0 || short.calls != 0 {
		t.Errorf("short asked for a short query: %+v", g)
	}
	keys := []string{}
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) != 5 {
		t.Errorf("groups = %v", keys)
	}
	e.Search(context.Background(), "ABC ", func(Group) {})
	if fast.calls != 1 {
		t.Errorf("fast asked %d times, want 1 (cached)", fast.calls)
	}
}

// TestPlay: the id goes back to its source without the prefix, with the
// opener of the entry.
func TestPlay(t *testing.T) {
	s := &src{}
	var opened string
	e := New(Entry{ID: "yt", Label: "youtube", Src: s, Open: func(_ context.Context, target string) error { opened = target; return nil }})
	if err := e.Play(context.Background(), "yt:abc:def"); err != nil {
		t.Fatal(err)
	}
	if s.played != "abc:def" || opened != "link:abc:def" {
		t.Errorf("played %q, opened %q", s.played, opened)
	}
	if e.Play(context.Background(), "nope:1") == nil || e.Play(context.Background(), "bad") == nil {
		t.Error("a bad id is not an error")
	}
}
