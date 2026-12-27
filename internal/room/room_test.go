package room

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/demo"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
)

const testConfig = `
room: { id: media, label: media room }
devices:
  shield: { adapter: fake, kind: tv-box, apps: [{ id: yt, label: youtube, launch: com.google.android.youtube.tv, color: "#e51400" }] }
  xbox: { adapter: fake, kind: console }
  soundbar: { adapter: fake, kind: soundbar }
  projector: { adapter: fake, kind: projector }
activities:
  - id: shield
    label: shield
    kind: watch
    pad: shield
    volume: soundbar
    now: shield
    target:
      soundbar: { power: on, input: shield }
      projector: { power: on }
      shield: { power: on, after: [soundbar] }
      xbox: { power: off }
  - id: xbox
    label: xbox
    kind: watch
    pad: xbox
    volume: soundbar
    target:
      soundbar: { power: on, input: xbox }
      xbox: { power: on }
      shield: { power: off }
  - id: music
    label: music
    kind: listen
    now: soundbar
    target:
      xbox: { power: off }
    on_play:
      shield: { power: off }
`

type rig struct {
	room *Room
	devs map[string]*fake.Device
	// scener is the scener of the room; withScener sets it.
	scener device.Scener
}

func newRig(t *testing.T, opts ...func(*Room)) *rig {
	t.Helper()
	cfg, err := config.Parse([]byte(testConfig + rigExtra))
	if err != nil {
		t.Fatal(err)
	}
	g := &rig{devs: map[string]*fake.Device{}, scener: rigScener}
	devs := map[string]device.Device{}
	for id, d := range cfg.Devices {
		f := fake.New(id, d.Kind)
		f.Delay, f.Warm = time.Millisecond, 30*time.Millisecond
		g.devs[id] = f
		devs[id] = f
	}
	g.room = New(cfg, devs, g.scener, t.Logf)
	for _, o := range opts {
		o(g.room)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go g.room.Run(ctx)
	return g
}

func (g *rig) waitIdle(t *testing.T) State {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := g.room.State(); !st.Running {
			return st
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("the activity did not end")
	return State{}
}

func TestStartActivityReachesTarget(t *testing.T) {
	g := newRig(t)
	g.devs["soundbar"].Set(func(s *device.State) { s.Input = "xbox" })
	if err := g.room.Start("shield"); err != nil {
		t.Fatal(err)
	}
	st := g.waitIdle(t)
	for _, s := range st.Progress {
		if s.Status != StepDone {
			t.Errorf("step %s = %s (%s), want done", s.Device, s.Status, s.Detail)
		}
	}
	if !st.Match {
		t.Error("match = false after the activity")
	}
	if p := g.devs["projector"].State().Power; p != device.PowerOn {
		t.Errorf("projector power = %q, want on (after warm-up)", p)
	}
	if in := g.devs["soundbar"].State().Input; in != "shield" {
		t.Errorf("soundbar input = %q", in)
	}
	if st.Pad == nil || st.Pad.Device != "shield" || st.Volume == nil || st.Volume.Device != "soundbar" {
		t.Errorf("pad or volume device wrong: %+v %+v", st.Pad, st.Volume)
	}
}

func TestNoToggleWhenAlreadyOn(t *testing.T) {
	g := newRig(t)
	g.devs["shield"].Set(func(s *device.State) { s.Power = device.PowerOn })
	g.room.Start("shield")
	g.waitIdle(t)
	if keys := g.devs["shield"].Keys(); len(keys) != 0 {
		t.Errorf("shield got keys %v", keys)
	}
	if p := g.devs["shield"].State().Power; p != device.PowerOn {
		t.Errorf("shield power = %q", p)
	}
}

func TestChangeByHandBreaksMatchAndFixRestores(t *testing.T) {
	g := newRig(t)
	g.room.Start("shield")
	g.waitIdle(t)
	g.devs["soundbar"].Set(func(s *device.State) { s.Input = "xbox" })
	if g.room.State().Match {
		t.Fatal("match = true after a change by hand")
	}
	g.room.Fix()
	if st := g.waitIdle(t); !st.Match {
		t.Fatalf("match = false after fix: %+v", st.Progress)
	}
}

func TestOfflineDeviceFails(t *testing.T) {
	g := newRig(t)
	g.devs["xbox"].Set(func(s *device.State) { s.Online = false; s.Power = device.PowerOn })
	g.room.Start("shield")
	st := g.waitIdle(t)
	for _, s := range st.Progress {
		if s.Device == "xbox" && s.Status != StepFail {
			t.Errorf("xbox step = %s, want fail", s.Status)
		}
	}
}

func TestInferActivityAfterRestart(t *testing.T) {
	g := newRig(t)
	for _, id := range []string{"soundbar", "xbox"} {
		g.devs[id].Set(func(s *device.State) { s.Power = device.PowerOn })
	}
	g.devs["soundbar"].Set(func(s *device.State) { s.Input = "xbox" })
	if got := g.room.State().Activity; got != "xbox" {
		t.Errorf("activity = %q, want xbox", got)
	}
}

func TestHoldNativeSendsDownAndUp(t *testing.T) {
	g := newRig(t)
	g.room.Start("shield")
	g.waitIdle(t)
	ok := func(err error) {
		if err != nil {
			t.Error(err)
		}
	}
	g.room.Key("", device.KeyDown, "down", ok)
	time.Sleep(20 * time.Millisecond)
	g.room.Key("", device.KeyDown, "up", ok)
	time.Sleep(20 * time.Millisecond)
	want := []string{"down/down", "down/up"}
	if got := g.devs["shield"].Keys(); !slices.Equal(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
}

func TestHoldEndsWhenPhoneGoesAway(t *testing.T) {
	g := newRig(t)
	g.room.Start("shield")
	g.waitIdle(t)
	g.room.Key("", device.KeyUp, "down", func(error) {})
	time.Sleep(holdTimeout + 150*time.Millisecond)
	got := g.devs["shield"].Keys()
	if len(got) != 2 || got[1] != "up/up" {
		t.Errorf("keys = %v, want a down and then an up from the timeout", got)
	}
}

func TestVolumeAndMute(t *testing.T) {
	g := newRig(t)
	g.room.Start("shield")
	g.waitIdle(t)
	g.room.Volume("up", func(error) {})
	time.Sleep(10 * time.Millisecond)
	g.room.Volume("mute", func(error) {})
	time.Sleep(20 * time.Millisecond)
	v := g.devs["soundbar"].State().Volume
	if v.Level != 33 || !v.Muted {
		t.Errorf("volume = %+v, want 33 and muted", v)
	}
}

// TestLateKeyIsDropped: a key press behind a slow command is not sent
// when it waited too long.
func TestLateKeyIsDropped(t *testing.T) {
	g := newRig(t)
	g.room.do("shield", func(ctx context.Context, d device.Device) error {
		time.Sleep(60 * time.Millisecond)
		return nil
	}, nil)
	errc := make(chan error, 2)
	g.room.doFresh("shield", 30*time.Millisecond, keyJob(device.KeyDown, device.Tap), func(err error) { errc <- err })
	g.room.doFresh("shield", time.Second, keyJob(device.KeyUp, device.Tap), func(err error) { errc <- err })
	if err := <-errc; !errors.Is(err, ErrStale) {
		t.Errorf("late key: err = %v, want ErrStale", err)
	}
	if err := <-errc; err != nil {
		t.Errorf("fresh key: err = %v", err)
	}
	if got := g.devs["shield"].Keys(); !slices.Equal(got, []string{"up/tap"}) {
		t.Errorf("keys = %v, want [up/tap]", got)
	}
}

// TestHandChangeLetsTheActivityGo: after a change by hand, the room shows
// the activity that matches, and does not keep asking to fix.
func TestHandChangeLetsTheActivityGo(t *testing.T) {
	g := newRig(t, func(r *Room) { r.handGrace, r.watchEvery = 50*time.Millisecond, 10*time.Millisecond })
	g.room.Start("xbox")
	g.waitIdle(t)
	// By hand: the Xbox goes off, the Shield goes on with the soundbar on its input.
	g.devs["xbox"].Set(func(s *device.State) { s.Power = device.PowerOff })
	g.devs["shield"].Set(func(s *device.State) { s.Power = device.PowerOn })
	g.devs["projector"].Set(func(s *device.State) { s.Power = device.PowerOn })
	g.devs["soundbar"].Set(func(s *device.State) { s.Input = "shield" })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := g.room.State(); st.Activity == "shield" && st.Match {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	st := g.room.State()
	t.Fatalf("activity = %q, match = %v; want shield, true", st.Activity, st.Match)
}

// TestOnPlay: choosing music leaves the Shield on; play turns it off.
func TestOnPlay(t *testing.T) {
	g := newRig(t, func(r *Room) { r.watchEvery = 10 * time.Millisecond })
	g.room.Start("shield")
	g.waitIdle(t)
	g.room.Start("music")
	g.waitIdle(t)
	time.Sleep(50 * time.Millisecond)
	if p := g.devs["shield"].State().Power; p != device.PowerOn {
		t.Fatalf("shield = %s after choosing music, want on", p)
	}
	g.devs["soundbar"].Set(func(s *device.State) { s.Now = &device.NowPlaying{Title: "a song", Playing: true} })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if g.devs["shield"].State().Power == device.PowerOff && !g.room.State().Running {
			if a := g.room.State().Activity; a != "music" {
				t.Errorf("activity = %q after on_play, want music", a)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("shield = %s after play, want off", g.devs["shield"].State().Power)
}

func TestSeek(t *testing.T) {
	g := newRig(t)
	g.room.Start("shield")
	g.waitIdle(t)
	g.devs["shield"].Set(func(s *device.State) { s.Now = &device.NowPlaying{Title: "a film", Duration: 600} })
	errc := make(chan error, 1)
	g.room.Seek(120, func(err error) { errc <- err })
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if n := g.devs["shield"].State().Now; n != nil && n.Position == 120 {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("now = %+v, want position 120", g.devs["shield"].State().Now)
}

// TestLaunchFromOff: a tap on a tile when the room is off starts the
// activity of the device, and then opens the app.
func TestLaunchFromOff(t *testing.T) {
	g := newRig(t)
	if apps := g.room.State().Apps; len(apps) != 1 || apps[0].Label != "youtube" || apps[0].Device != "shield" || apps[0].Color != "#e51400" {
		t.Fatalf("apps = %+v", apps)
	}
	errc := make(chan error, 1)
	g.room.Launch("shield", "yt", func(err error) { errc <- err })
	select {
	case err := <-errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no result")
	}
	if a := g.room.State().Activity; a != "shield" {
		t.Errorf("activity = %q, want shield", a)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if g.devs["shield"].State().App == "com.google.android.youtube.tv" {
			// The room shows the label of the tile, not the package.
			for _, d := range g.room.State().Devices {
				if d.ID == "shield" && d.State.App != "youtube" {
					t.Errorf("app in the room state = %q, want youtube", d.State.App)
				}
			}
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("app = %q", g.devs["shield"].State().App)
}

func TestLaunchUnknownApp(t *testing.T) {
	g := newRig(t)
	errc := make(chan error, 1)
	g.room.Launch("shield", "nope", func(err error) { errc <- err })
	if err := <-errc; err == nil {
		t.Fatal("no error for an unknown app")
	}
}

// rigScener and rigExtra are the scener and more setup of the next newRig.
var (
	rigScener device.Scener
	rigExtra  string
)

// TestControlKeepsTheRoom: a tap on the lights or the blinds works them,
// and never changes the activity or a device of the room.
func TestControlKeepsTheRoom(t *testing.T) {
	sc := demo.NewScener()
	rigScener, rigExtra = sc, "controls:\n  - { id: lights, entity: light.living_room }\n  - { id: blinds, entity: cover.living_room_blinds }\n"
	defer func() { rigScener, rigExtra = nil, "" }()
	g := newRig(t)
	if err := g.room.Start("shield"); err != nil {
		t.Fatal(err)
	}
	g.waitIdle(t)
	before := map[string]device.Power{}
	for id, d := range g.devs {
		before[id] = d.State().Power
	}
	for _, id := range []string{"lights", "blinds"} {
		errc := make(chan error, 1)
		g.room.Control(id, func(err error) { errc <- err })
		if err := <-errc; err != nil {
			t.Fatal(err)
		}
	}
	if st := sc.Status("light.living_room"); st != "off" {
		t.Errorf("lights = %q, want off after a tap on lights that were on", st)
	}
	if st := sc.Status("cover.living_room_blinds"); st != "closing" {
		t.Errorf("blinds = %q, want closing after a tap on open blinds", st)
	}
	time.Sleep(50 * time.Millisecond)
	s := g.room.State()
	if s.Activity != "shield" {
		t.Errorf("activity = %q after the controls, want shield", s.Activity)
	}
	for id, d := range g.devs {
		if d.State().Power != before[id] {
			t.Errorf("%s: power %s after the controls, was %s", id, d.State().Power, before[id])
		}
	}
	var lights Control
	for _, c := range s.Controls {
		if c.ID == "lights" {
			lights = c
		}
	}
	if lights.State != "off" || lights.Kind != "light" || lights.Icon != "bulb" {
		t.Errorf("lights in the state = %+v", lights)
	}
}

// TestControlOfManyBlinds: one control works all its blinds, and it is
// open when one is open.
func TestControlOfManyBlinds(t *testing.T) {
	sc := demo.NewScener()
	rigScener, rigExtra = sc, "controls:\n  - { id: blinds, entities: [cover.a, cover.b] }\n"
	defer func() { rigScener, rigExtra = nil, "" }()
	g := newRig(t)
	errc := make(chan error, 1)
	g.room.Control("blinds", func(err error) { errc <- err })
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	if a, b := sc.Status("cover.a"), sc.Status("cover.b"); a != "closing" || b != "closing" {
		t.Fatalf("blinds = %q, %q, want both closing", a, b)
	}
	for _, c := range g.room.State().Controls {
		if c.ID == "blinds" && c.State != "closing" {
			t.Errorf("state = %q, want closing", c.State)
		}
	}
}
