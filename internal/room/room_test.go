package room

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
)

const testConfig = `
room: { id: media, label: media room }
devices:
  shield: { adapter: fake, kind: tv-box }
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
`

type rig struct {
	room *Room
	devs map[string]*fake.Device
}

func newRig(t *testing.T) *rig {
	t.Helper()
	cfg, err := config.Parse([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	g := &rig{devs: map[string]*fake.Device{}}
	devs := map[string]device.Device{}
	for id, d := range cfg.Devices {
		f := fake.New(id, d.Kind)
		f.Delay, f.Warm = time.Millisecond, 30*time.Millisecond
		g.devs[id] = f
		devs[id] = f
	}
	g.room = New(cfg, devs, nil, t.Logf)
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
