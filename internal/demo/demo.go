// Package demo makes the demo room: fake devices, made-up content, and
// generated art. It needs no devices and no network.
package demo

import (
	"context"
	_ "embed"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
	"github.com/runewake2/armrest/internal/lyrics"
)

//go:embed demo.yaml
var setup []byte

// Room returns the setup and the devices of the demo room. The room
// starts with the Shield activity on, in the middle of a film.
func Room() (*config.Config, map[string]device.Device, map[string]*fake.Device) {
	cfg, err := config.Parse(setup)
	if err != nil {
		panic(err)
	}
	fakes := map[string]*fake.Device{}
	devs := map[string]device.Device{}
	for id, d := range cfg.Devices {
		f := fake.New(id, d.Kind)
		f.Delay = 300 * time.Millisecond
		f.Warm = 6 * time.Second
		fakes[id], devs[id] = f, f
	}
	now := time.Now()
	fakes["soundbar"].Set(func(s *device.State) { s.Power, s.Input = device.PowerOn, "shield" })
	fakes["projector"].Set(func(s *device.State) { s.Power = device.PowerOn })
	fakes["shield"].Set(func(s *device.State) {
		s.Power, s.App = device.PowerOn, "jellyfin"
		s.Now = &device.NowPlaying{Title: "The Long Quiet", Subtitle: "2024 · drama", Art: "/art/demo/the-long-quiet",
			Playing: true, Position: 41*60 + 12, Duration: 112 * 60, Since: now}
	})
	fakes["xbox"].Set(func(s *device.State) {
		s.App = "home"
		s.Now = nil
	})
	// A queue of made-up tracks; the first plays, paused.
	fakes["music"].SetQueue([]device.QueueItem{
		{ID: "1", Title: "Paper Lanterns", Subtitle: "Harbor Lights · Low Tide", Art: "/art/demo/paper-lanterns", Length: 241},
		{ID: "2", Title: "Salt and Signal", Subtitle: "Harbor Lights · Low Tide", Art: "/art/demo/salt-and-signal", Length: 198},
		{ID: "3", Title: "Northbound", Subtitle: "The Quiet Rooms · Field Notes", Art: "/art/demo/northbound", Length: 263},
		{ID: "4", Title: "Glasshouse", Subtitle: "Mira Sol · Glasshouse", Art: "/art/demo/glasshouse", Length: 225},
		{ID: "5", Title: "Small Hours", Subtitle: "Mira Sol · Glasshouse", Art: "/art/demo/small-hours", Length: 204},
		{ID: "6", Title: "Ferris Light", Subtitle: "Coastline Club · Summer Static", Art: "/art/demo/ferris-light", Length: 187},
		{ID: "7", Title: "Weathervane", Subtitle: "The Quiet Rooms · Field Notes", Art: "/art/demo/weathervane", Length: 251},
	})
	fakes["music"].Set(func(s *device.State) {
		if s.Now != nil {
			s.Now.Playing, s.Now.Position, s.Now.Since = false, 74, now
		}
	})
	return cfg, devs, fakes
}

// Lyrics are the lyrics of the demo: made-up synced lines for the first
// track of the queue, none for the others.
func Lyrics(track string) lyrics.Lyrics {
	if track != "Paper Lanterns" {
		return lyrics.Lyrics{}
	}
	return lyrics.Lyrics{Found: true, Synced: lyrics.ParseLRC(`[00:58.00] We hung the lanterns on the line
[01:04.00] Paper moons above the tide
[01:10.00] Every window full of light
[01:16.00] And the harbor holding still tonight
[01:23.00] Oh, the boats come in slow
[01:29.00] Carry all we used to know
[01:35.00] Paper lanterns, burning low
[01:41.00] Light the way, and let it go
[01:50.00]
[02:02.00] Salt on the railing, rope in our hands
[02:08.00] Counting the stars like grains of sand
[02:14.00] You said the dark was only a door
[02:20.00] We left it open, wanting more
[02:27.00] Oh, the boats come in slow
[02:33.00] Carry all we used to know
[02:39.00] Paper lanterns, burning low
[02:45.00] Light the way, and let it go`)}
}

// Scener turns on demo scenes, which do nothing, and works demo controls:
// a light turns on at once, and a cover moves for a second.
type Scener struct {
	mu    sync.Mutex
	state map[string]string
	watch map[string][]func()
}

// NewScener returns a demo scener with the lights on and the blinds open.
func NewScener() *Scener {
	return &Scener{state: map[string]string{}, watch: map[string][]func(){}}
}

// Scene does nothing.
func (*Scener) Scene(ctx context.Context, id string) error { return nil }

// Switch works a demo control.
func (s *Scener) Switch(ctx context.Context, entity, action string) error {
	switch action {
	case "on", "off":
		s.set(entity, action)
	case "open", "close":
		moving := map[string]string{"open": "opening", "close": "closing"}[action]
		end := map[string]string{"open": "open", "close": "closed"}[action]
		s.set(entity, moving)
		time.AfterFunc(time.Second, func() { s.set(entity, end) })
	default:
		return fmt.Errorf("no action %q", action)
	}
	return nil
}

// Status is the state of a demo control: on for a light and open for a
// cover until a change.
func (s *Scener) Status(entity string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.state[entity]; ok {
		return st
	}
	if strings.HasPrefix(entity, "cover.") {
		return "open"
	}
	return "on"
}

// Watch calls f after each change of the entity.
func (s *Scener) Watch(entity string, f func()) {
	s.mu.Lock()
	s.watch[entity] = append(s.watch[entity], f)
	s.mu.Unlock()
}

func (s *Scener) set(entity, st string) {
	s.mu.Lock()
	s.state[entity] = st
	fs := append([]func(){}, s.watch[entity]...)
	s.mu.Unlock()
	for _, f := range fs {
		f()
	}
}

// Art draws a flat, made-up cover in the Metro style for a name.
func Art(ctx context.Context, name string) (string, []byte, error) {
	h := fnv.New32a()
	h.Write([]byte(name))
	v := h.Sum32()
	hue := int(v % 360)
	var b strings.Builder
	// One hue in three shades, flat, as a Zune cover.
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 400"><rect width="400" height="400" fill="hsl(%d,40%%,14%%)"/>`, hue)
	fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%d" fill="hsl(%d,65%%,58%%)"/>`, 140+v%120, 120+v/9%80, 80+v/11%50, hue)
	fmt.Fprintf(&b, `<rect x="0" y="%d" width="400" height="200" fill="hsl(%d,45%%,30%%)" opacity=".9"/>`, 270+v/13%40, hue)
	b.WriteString(`</svg>`)
	return "image/svg+xml", []byte(b.String()), nil
}
