// Package fake has simulated devices for the demo mode and the tests. A
// fake device acts after a short delay, as a real device does, and
// reports its state as observed.
package fake

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

// Device is a simulated device of one kind: tv-box, console, projector,
// soundbar, or music.
type Device struct {
	id   string
	kind string
	// Delay is the time from a command to the change of the state.
	Delay time.Duration
	// Warm is the warm-up time of a projector.
	Warm time.Duration

	mu      sync.Mutex
	st      device.State
	changed func()
	text    string
	sets    int // SetVolume calls
	keys    []string
	clock   func() time.Time
}

// New returns a fake device. The state starts off and online.
func New(id, kind string) *Device {
	d := &Device{id: id, kind: kind, Delay: 30 * time.Millisecond, Warm: 4 * time.Second, clock: time.Now}
	d.st = device.State{Online: true, Observed: true, Power: device.PowerOff}
	switch kind {
	case "soundbar":
		d.st.Volume = &device.Volume{Level: 32}
		d.st.Input = "shield"
	case "music":
		d.st.Power = device.PowerOn
		d.st.Volume = &device.Volume{Level: 45}
	}
	return d
}

// ID returns the id.
func (d *Device) ID() string { return d.id }

// State returns the state.
func (d *Device) State() device.State {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.st
	if s.Volume != nil {
		v := *s.Volume
		s.Volume = &v
	}
	if s.Now != nil {
		n := *s.Now
		s.Now = &n
	}
	return s
}

// Run keeps the change callback until ctx ends.
func (d *Device) Run(ctx context.Context, changed func()) {
	d.mu.Lock()
	d.changed = changed
	d.mu.Unlock()
	<-ctx.Done()
}

// Keys returns the keys that the device got, as "key/press".
func (d *Device) Keys() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.keys...)
}

// Text returns the text of the focused field.
func (d *Device) Text() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.text
}

// Set changes the state at once, for the demo and the tests.
func (d *Device) Set(f func(*device.State)) {
	d.mu.Lock()
	f(&d.st)
	cb := d.changed
	d.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// later changes the state after the delay.
func (d *Device) later(delay time.Duration, f func(*device.State)) {
	time.AfterFunc(delay, func() { d.Set(f) })
}

func (d *Device) online() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.st.Online {
		return fmt.Errorf("%s: offline", d.id)
	}
	return nil
}

// CanHold tells that the fake supports a true hold.
func (d *Device) CanHold() bool { return d.kind == "tv-box" || d.kind == "console" }

// Key records a key.
func (d *Device) Key(ctx context.Context, k device.Key, p device.Press) error {
	if err := d.online(); err != nil {
		return err
	}
	d.mu.Lock()
	d.keys = append(d.keys, string(k)+"/"+string(p))
	if len(d.keys) > 200 {
		d.keys = d.keys[100:]
	}
	d.mu.Unlock()
	if k == device.KeyPlayPause && p != device.Up {
		return d.Media(ctx, device.MediaPlayPause)
	}
	return nil
}

// SetText sets the text of the focused field.
func (d *Device) SetText(ctx context.Context, text string) error {
	if err := d.online(); err != nil {
		return err
	}
	d.mu.Lock()
	d.text = text
	d.mu.Unlock()
	return nil
}

// EditText deletes del characters at the end of the text, then adds
// insert, as a field with the cursor at its end does.
func (d *Device) EditText(ctx context.Context, del int, insert string) error {
	if err := d.online(); err != nil {
		return err
	}
	d.mu.Lock()
	r := []rune(d.text)
	d.text = string(r[:max(0, len(r)-del)]) + insert
	d.mu.Unlock()
	return nil
}

// AskText acts as a device that shows its keyboard: a text field has the
// focus.
func (d *Device) AskText() {
	d.later(0, func(s *device.State) { s.TextField = true; s.TextAsks++ })
}

// SetPower turns the device on or off. A projector warms up first.
func (d *Device) SetPower(ctx context.Context, on bool) error {
	if err := d.online(); err != nil {
		return err
	}
	if d.kind == "projector" && on {
		d.later(d.Delay, func(s *device.State) { s.Power = device.PowerWarming })
		d.later(d.Delay+d.Warm, func(s *device.State) { s.Power = device.PowerOn })
		return nil
	}
	d.later(d.Delay, func(s *device.State) {
		if on {
			s.Power = device.PowerOn
		} else {
			s.Power = device.PowerOff
			s.App = ""
		}
	})
	return nil
}

// SetInput selects an input.
func (d *Device) SetInput(ctx context.Context, input string) error {
	if err := d.online(); err != nil {
		return err
	}
	d.later(d.Delay, func(s *device.State) { s.Input = input })
	return nil
}

// SetVolume sets the level.
func (d *Device) SetVolume(ctx context.Context, level int) error {
	if err := d.online(); err != nil {
		return err
	}
	d.mu.Lock()
	d.sets++
	n := d.sets
	d.mu.Unlock()
	d.later(d.Delay/2, func(s *device.State) {
		// The timers can end out of order: only the last set counts.
		// Set holds d.mu.
		if n != d.sets {
			return
		}
		if s.Volume == nil {
			s.Volume = &device.Volume{}
		}
		s.Volume.Level = max(0, min(100, level))
		s.Volume.Muted = false
	})
	return nil
}

// VolumeSets is the number of SetVolume calls.
func (d *Device) VolumeSets() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sets
}

// VolumeStep changes the volume by 1.
func (d *Device) VolumeStep(ctx context.Context, up bool) error {
	if err := d.online(); err != nil {
		return err
	}
	d.later(d.Delay/2, func(s *device.State) {
		if s.Volume == nil {
			s.Volume = &device.Volume{}
		}
		if up && s.Volume.Level < 100 {
			s.Volume.Level++
		}
		if !up && s.Volume.Level > 0 {
			s.Volume.Level--
		}
		s.Volume.Muted = false
	})
	return nil
}

// SetMute mutes or unmutes.
func (d *Device) SetMute(ctx context.Context, muted bool) error {
	if err := d.online(); err != nil {
		return err
	}
	d.later(d.Delay/2, func(s *device.State) {
		if s.Volume == nil {
			s.Volume = &device.Volume{}
		}
		s.Volume.Muted = muted
	})
	return nil
}

// Media plays, pauses, or skips.
// Launch opens an app: the app is the target, and the device turns on.
func (d *Device) Launch(ctx context.Context, target string) error {
	if err := d.online(); err != nil {
		return err
	}
	d.later(d.Delay, func(s *device.State) { s.Power, s.App = device.PowerOn, target })
	return nil
}

// Seek moves the position.
func (d *Device) Seek(ctx context.Context, seconds float64) error {
	if err := d.online(); err != nil {
		return err
	}
	now := d.clock()
	d.later(d.Delay/2, func(s *device.State) {
		if s.Now != nil {
			s.Now.Position, s.Now.Since = seconds, now
		}
	})
	return nil
}

func (d *Device) Media(ctx context.Context, a device.Media) error {
	if err := d.online(); err != nil {
		return err
	}
	now := d.clock()
	d.later(d.Delay/2, func(s *device.State) {
		if s.Now == nil {
			return
		}
		pos := s.Now.Position
		if s.Now.Playing {
			pos += now.Sub(s.Now.Since).Seconds()
		}
		switch a {
		case device.MediaPlayPause:
			s.Now.Playing = !s.Now.Playing
		case device.MediaNext, device.MediaPrevious:
			pos = 0
		}
		s.Now.Position, s.Now.Since = pos, now
	})
	return nil
}
