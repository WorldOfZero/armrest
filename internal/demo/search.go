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

// catalog is the made-up library of the demo, by search source.
var catalog = map[string][]search.Result{
	"jellyfin": {
		{ID: "paper-harbor", Title: "Paper Harbor", Subtitle: "film · 2021", Kind: "film"},
		{ID: "the-long-static", Title: "The Long Static", Subtitle: "show · 2023", Kind: "show"},
		{ID: "lantern-season", Title: "Lantern Season", Subtitle: "show · 2019", Kind: "show"},
		{ID: "northbound-express", Title: "Northbound Express", Subtitle: "film · 2018", Kind: "film"},
		{ID: "the-long-quiet", Title: "The Long Quiet", Subtitle: "film · 2024", Kind: "film"},
		{ID: "glass-coast", Title: "Glass Coast", Subtitle: "show · 2024", Kind: "show"},
	},
	"roon": {
		{ID: "low-tide", Title: "Low Tide", Subtitle: "album · Harbor Lights", Kind: "album"},
		{ID: "field-notes", Title: "Field Notes", Subtitle: "album · The Quiet Rooms", Kind: "album"},
		{ID: "glasshouse", Title: "Glasshouse", Subtitle: "album · Mira Sol", Kind: "album"},
		{ID: "harbor-lights", Title: "Harbor Lights", Subtitle: "artist", Kind: "artist"},
		{ID: "paper-lanterns", Title: "Paper Lanterns", Subtitle: "track · Harbor Lights", Kind: "track"},
		{ID: "salt-and-signal", Title: "Salt and Signal", Subtitle: "track · Harbor Lights", Kind: "track"},
	},
	"youtube": {
		{ID: "rain-harbor", Title: "Rain on the harbor, three hours", Subtitle: "Slow Rooms", Kind: "video"},
		{ID: "lantern-making", Title: "How paper lanterns are made", Subtitle: "Maker Hour", Kind: "video"},
		{ID: "long-static-review", Title: "The Long Static, every episode reviewed", Subtitle: "Screen Notes", Kind: "video"},
		{ID: "glass-coast-trailer", Title: "Glass Coast: the trailer", Subtitle: "Coastline Studio", Kind: "video"},
	},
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
	for _, r := range catalog[s.id] {
		if strings.Contains(strings.ToLower(r.Title+" "+r.Subtitle), q) {
			r.Art = "/art/demo/" + r.ID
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
		if s.id == "roon" {
			sub = "Harbor Lights · " + r.Title
		}
		s.dev.Set(func(st *device.State) {
			if app != "" {
				st.App = app
			}
			st.Now = &device.NowPlaying{Title: title, Subtitle: sub, Art: "/art/demo/" + id, Playing: true, Duration: dur, Since: time.Now()}
		})
		return nil
	}
	return fmt.Errorf("demo: no result %q", id)
}
