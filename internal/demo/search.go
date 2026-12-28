package demo

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
	"github.com/runewake2/armrest/internal/search"
)

// catalog is the library of the demo, by search source: real films,
// albums and videos, so the renders read as a real room. The art is drawn
// from the name (see Art), or read from the art folder of the demo; no
// real art is in the repo.
var catalog = map[string][]entry{
	"jellyfin": {
		{Result: search.Result{ID: "i-saw-the-tv-glow", Title: "I Saw the TV Glow", Subtitle: "film · 2024", Kind: "film"}},
		{Result: search.Result{ID: "nimona", Title: "Nimona", Subtitle: "film · 2023", Kind: "film"}},
		{Result: search.Result{ID: "kpop-demon-hunters", Title: "KPop Demon Hunters", Subtitle: "film · 2025", Kind: "film"}},
		{Result: search.Result{ID: "bound", Title: "Bound", Subtitle: "film · 1996", Kind: "film"}},
		{Result: search.Result{ID: "tank-girl", Title: "Tank Girl", Subtitle: "film · 1995", Kind: "film"}},
	},
	"roon": {
		{Result: search.Result{ID: "pitfalls", Title: "Pitfalls", Subtitle: "album · Leprous", Kind: "album"}, now: "Leprous · Pitfalls"},
		{Result: search.Result{ID: "altered-state", Title: "Altered State", Subtitle: "album · TesseracT", Kind: "album"}, now: "TesseracT · Altered State"},
		{Result: search.Result{ID: "fortress", Title: "Fortress", Subtitle: "album · Protest the Hero", Kind: "album"}, now: "Protest the Hero · Fortress"},
		{Result: search.Result{ID: "elegy", Title: "Elegy", Subtitle: "album · Shadow of Intent", Kind: "album"}, now: "Shadow of Intent · Elegy"},
		{Result: search.Result{ID: "press-start", Title: "Press Start", Subtitle: "album · Samurai Pizza Cats", Kind: "album"}, now: "Samurai Pizza Cats · Press Start"},
		{Result: search.Result{ID: "leprous", Title: "Leprous", Subtitle: "artist · 14 albums", Kind: "artist"}, now: "Leprous"},
		{Result: search.Result{ID: "tesseract", Title: "TesseracT", Subtitle: "artist · 9 albums", Kind: "artist"}, now: "TesseracT"},
		{Result: search.Result{ID: "below", Title: "Below", Subtitle: "track · Leprous", Kind: "track"}, art: "pitfalls", now: "Leprous · Pitfalls"},
		{Result: search.Result{ID: "nocturne", Title: "Of Mind - Nocturne", Subtitle: "track · TesseracT", Kind: "track"}, art: "altered-state", now: "TesseracT · Altered State"},
	},
	"youtube": {
		{Result: search.Result{ID: "line-goes-up", Title: "Line Goes Up – The Problem With NFTs", Subtitle: "Folding Ideas", Kind: "video"}},
		{Result: search.Result{ID: "flat-earth", Title: "In Search Of A Flat Earth", Subtitle: "Folding Ideas", Kind: "video"}},
		{Result: search.Result{ID: "vertical-dramas", Title: "The Weird World of Vertical Dramas", Subtitle: "Philosophy Tube", Kind: "video"}},
		{Result: search.Result{ID: "brown", Title: "Brown; color is weird", Subtitle: "Technology Connections", Kind: "video"}},
	},
}

// entry is a result of the catalog, with the art it shares (the album of a
// track), and the subtitle of what plays (artist · album).
type entry struct {
	search.Result
	art, now string
}

func (e entry) artKey() string {
	if e.art != "" {
		return e.art
	}
	return e.ID
}

// Source is a search source of the demo, with made-up results. A result
// plays on dev: it opens the app (or the link) and plays the result.
func Source(id string, dev *fake.Device) search.Source { return &source{id: id, dev: dev} }

type source struct {
	id  string
	dev *fake.Device
}

func (s *source) Search(ctx context.Context, q string) ([]search.Result, error) {
	time.Sleep(time.Duration(80+40*len(s.id)) * time.Millisecond) // sources answer at their own pace
	q = strings.ToLower(q)
	var out []search.Result
	for _, e := range catalog[s.id] {
		if strings.Contains(strings.ToLower(e.Title+" "+e.Subtitle), q) {
			r := e.Result
			r.Art = "/art/demo/" + e.artKey()
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *source) Play(ctx context.Context, id string, open search.Opener) error {
	for _, r := range catalog[s.id] {
		if r.ID != id {
			continue
		}
		target := ""
		if s.id == "youtube" {
			target = "https://www.youtube.com/watch?v=" + id
		}
		if err := open(ctx, target); err != nil {
			return err
		}
		app := map[string]string{"jellyfin": "moonfin", "youtube": "youtube"}[s.id]
		dur := map[string]float64{"jellyfin": 6600, "roon": 240, "youtube": 900}[s.id]
		title, sub := r.Title, r.Subtitle
		if r.now != "" {
			sub = r.now
		}
		s.dev.Set(func(st *device.State) {
			if app != "" {
				st.App = app
			}
			st.Now = &device.NowPlaying{Title: title, Subtitle: sub, Art: "/art/demo/" + r.artKey(), Playing: true, Duration: dur, Since: time.Now()}
		})
		return nil
	}
	return fmt.Errorf("demo: no result %q", id)
}
