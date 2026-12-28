// Package demo makes the demo room: fake devices, made-up content, and
// generated art. It needs no devices and no network.
package demo

import (
	"context"
	_ "embed"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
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
		s.Now = &device.NowPlaying{Title: "I Saw the TV Glow", Subtitle: "2024 · drama", Art: "/art/demo/i-saw-the-tv-glow",
			Playing: true, Position: 41*60 + 12, Duration: 100 * 60, Since: now}
	})
	fakes["xbox"].Set(func(s *device.State) {
		s.App = "home"
		s.Now = nil
	})
	// A queue of real tracks; the first plays, paused. The tracks of an
	// album share its art.
	fakes["music"].SetQueue([]device.QueueItem{
		{ID: "1", Title: "Below", Subtitle: "Leprous · Pitfalls", Art: "/art/demo/pitfalls", Length: 361},
		{ID: "2", Title: "Of Mind - Nocturne", Subtitle: "TesseracT · Altered State", Art: "/art/demo/altered-state", Length: 343},
		{ID: "3", Title: "Bloodmeat", Subtitle: "Protest the Hero · Fortress", Art: "/art/demo/fortress", Length: 283},
		{ID: "4", Title: "Elegy", Subtitle: "Shadow of Intent · Elegy", Art: "/art/demo/elegy", Length: 300},
		{ID: "5", Title: "Luminary", Subtitle: "TesseracT · Sonder", Art: "/art/demo/sonder", Length: 290},
		{ID: "6", Title: "Alleviate", Subtitle: "Leprous · Pitfalls", Art: "/art/demo/pitfalls", Length: 223},
		{ID: "7", Title: "Sequoia Throne", Subtitle: "Protest the Hero · Fortress", Art: "/art/demo/fortress", Length: 230},
	})
	fakes["music"].Set(func(s *device.State) {
		if s.Now != nil {
			s.Now.Playing, s.Now.Position, s.Now.Since = false, 74, now
		}
	})
	return cfg, devs, fakes
}

// Lyrics are the lyrics of the demo, for the first track of the queue:
// <track>.lrc of ArtDir (below.lrc), synced lyrics in the LRC format, for
// renders with the real words, which stay out of the repo like the art.
// With no file, they are lines that say what the view does, in time.
func Lyrics(track string) lyrics.Lyrics {
	if track != "Below" {
		return lyrics.Lyrics{}
	}
	if ArtDir != "" {
		if b, err := os.ReadFile(filepath.Join(ArtDir, strings.ToLower(track)+".lrc")); err == nil {
			return lyrics.Lyrics{Found: true, Synced: lyrics.ParseLRC(string(b))}
		}
	}
	return lyrics.Lyrics{Found: true, Synced: lyrics.ParseLRC(`[00:58.00] The lyrics of the song show here
[01:04.00] One line at a time, in time with the song
[01:10.00] The line that plays now is bright
[01:16.00] The lines before it fade
[01:23.00] And the next lines wait below
[01:29.00] They come from LRCLIB, by the title and the artist
[01:35.00] A song with no synced lyrics shows its plain text
[01:41.00] And a song with none says so
[01:50.00]
[02:02.00] A tap on lyrics again goes back to the cover
[02:08.00] The demo has lyrics for this track only`)}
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

// ArtDir, when set, is a folder of art for the demo: <name>.jpg, .png or
// .webp, such as pitfalls.jpg or i-saw-the-tv-glow.jpg. It is for renders
// with real art, which stays out of the repo. A name with no file there
// gets a drawn cover.
var ArtDir string

// Art returns the art of a name: the file of ArtDir, or a flat cover in
// the Metro style, drawn from the name.
func Art(ctx context.Context, name string) (string, []byte, error) {
	if ArtDir != "" && !strings.ContainsAny(name, "/\\.") {
		for ext, typ := range map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"} {
			if b, err := os.ReadFile(filepath.Join(ArtDir, name+ext)); err == nil {
				return typ, b, nil
			}
		}
	}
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
