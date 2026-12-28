// Package search finds films, shows, music and videos in the sources of
// the room (Jellyfin, Roon, YouTube, and more later), and plays a result
// on the right device ([[search]]).
//
// The shape follows the federated search of taildash: each source answers
// on its own, and the engine gives each group as soon as its source
// answers, so a slow source never holds back a fast one.
package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Result is one thing that a source found.
type Result struct {
	// ID is the id of the result for Play. The engine prefixes it with the
	// id of the source.
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	// Art is a path on the Armrest server, or an https URL.
	Art string `json:"art,omitempty"`
	// Kind is film, show, album, artist, track, playlist or video.
	Kind string `json:"kind,omitempty"`
}

// Opener opens what a result needs on its device before it plays: target
// is a link to open on the device (a video), or empty for the app of the
// source. It starts the activity first when the room is off, and returns
// when the link or the app is open.
type Opener func(ctx context.Context, target string) error

// Source is a service that can search and play. A new service is a new
// Source: the engine, the server and the page do not change.
type Source interface {
	// Search returns the best results for q, at most a few.
	Search(ctx context.Context, q string) ([]Result, error)
	// Play plays the result with the id that Search gave. open opens the
	// app or a link on the device of the source.
	Play(ctx context.Context, id string, open Opener) error
}

// Entry is a source of the engine, with its place in the room.
type Entry struct {
	// ID names the source in result ids, such as "jellyfin".
	ID string
	// Label is the name of its group on the page, such as "watch".
	Label string
	// MinLen is the fewest letters before the source is asked; a source
	// with a cost for each search (YouTube) asks only for longer words.
	MinLen int
	// Src is the source, or nil when it cannot work: Off says why.
	Src Source
	Off string
	// Open opens the app or a link on the device of the source.
	Open Opener
}

// Group is the answer of one source to one search.
type Group struct {
	Source string   `json:"source"`
	Label  string   `json:"label"`
	Items  []Result `json:"items"`
	// Error is a short line when the source did not answer, or is off.
	Error string `json:"error,omitempty"`
}

// Info names a source for the filters of the page.
type Info struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Timeout is the longest wait for one source.
var Timeout = 6 * time.Second

// cacheFor is how long an answer is kept.
const cacheFor = time.Minute

type cached struct {
	at    time.Time
	items []Result
}

// Engine asks all the sources.
type Engine struct {
	// Logf, when set, logs why a source did not answer.
	Logf    func(string, ...any)
	entries []Entry
	mu      sync.Mutex
	cache   map[string]cached
}

// New returns an engine with the sources, in the order of the page.
func New(entries ...Entry) *Engine {
	return &Engine{entries: entries, cache: map[string]cached{}}
}

// Sources names the sources, in the order of the page.
func (e *Engine) Sources() []Info {
	if e == nil {
		return nil
	}
	var out []Info
	for _, en := range e.entries {
		out = append(out, Info{ID: en.ID, Label: en.Label})
	}
	return out
}

// Search asks every source for q at the same time, and calls emit with
// the group of each source as soon as it answers (from more goroutines).
// It returns when all have answered.
func (e *Engine) Search(ctx context.Context, q string, emit func(Group)) {
	q = strings.TrimSpace(q)
	if e == nil || q == "" {
		return
	}
	var wg sync.WaitGroup
	for _, en := range e.entries {
		g := Group{Source: en.ID, Label: en.Label, Items: []Result{}}
		switch {
		case en.Src == nil:
			g.Error = en.Off
			emit(g)
			continue
		case utf8.RuneCountInString(q) < en.MinLen:
			emit(g)
			continue
		}
		wg.Add(1)
		go func(en Entry) {
			defer wg.Done()
			items, err := e.ask(ctx, en, q)
			if err != nil {
				if ctx.Err() != nil {
					return // a newer search replaced this one
				}
				if e.Logf != nil {
					e.Logf("search: %s: %q: %v", en.ID, q, err)
				}
				g.Error = "did not answer"
				if errors.Is(err, context.DeadlineExceeded) {
					g.Error = "too slow"
				}
			}
			for _, it := range items {
				it.ID = en.ID + ":" + it.ID
				g.Items = append(g.Items, it)
			}
			emit(g)
		}(en)
	}
	wg.Wait()
}

func (e *Engine) ask(ctx context.Context, en Entry, q string) ([]Result, error) {
	k := en.ID + "\x00" + strings.ToLower(q)
	e.mu.Lock()
	c, ok := e.cache[k]
	e.mu.Unlock()
	if ok && time.Since(c.at) < cacheFor {
		return c.items, nil
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	items, err := en.Src.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	if len(e.cache) > 500 {
		e.cache = map[string]cached{}
	}
	e.cache[k] = cached{at: time.Now(), items: items}
	e.mu.Unlock()
	return items, nil
}

// Play plays the result with id, as Search gave it.
func (e *Engine) Play(ctx context.Context, id string) error {
	src, rest, ok := strings.Cut(id, ":")
	if e == nil || !ok {
		return fmt.Errorf("search: bad result %q", id)
	}
	for _, en := range e.entries {
		if en.ID != src {
			continue
		}
		if en.Src == nil {
			return fmt.Errorf("%s: %s", en.Label, en.Off)
		}
		open := en.Open
		if open == nil {
			open = func(context.Context, string) error { return nil }
		}
		return en.Src.Play(ctx, rest, open)
	}
	return fmt.Errorf("search: no source %q", src)
}
