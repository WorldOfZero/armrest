// Package split joins two paths to one device: a fast path for the
// controls, and a second path for what plays now. The Shield takes its
// keys, holds, text, power and apps directly on the LAN (atvremote), and
// what plays now from its Cast entity in Home Assistant, which has the
// title, the picture and the position that the remote protocol does not.
package split

import (
	"context"
	"fmt"

	"github.com/runewake2/armrest/internal/device"
)

// Device is the main device, with Now and the position from a second
// device.
type Device struct {
	main device.Device
	now  device.Device
}

// New joins main, which takes all commands, and now, which gives what
// plays now and seeks.
func New(main, now device.Device) *Device { return &Device{main: main, now: now} }

// ID is the id of the main device.
func (d *Device) ID() string { return d.main.ID() }

// State is the state of the main device, with what plays now from the
// second device.
func (d *Device) State() device.State {
	s := d.main.State()
	n := d.now.State()
	if n.Online && n.Now != nil {
		s.Now = n.Now
	}
	if s.App == "" {
		s.App = n.App
	}
	return s
}

// Run runs both paths.
func (d *Device) Run(ctx context.Context, changed func()) {
	go d.now.Run(ctx, changed)
	d.main.Run(ctx, changed)
}

// Key goes to the main device.
func (d *Device) Key(ctx context.Context, k device.Key, p device.Press) error {
	if m, ok := d.main.(device.Keyer); ok {
		return m.Key(ctx, k, p)
	}
	return fmt.Errorf("%s: no keys", d.ID())
}

// CanHold is true when the main device holds keys.
func (d *Device) CanHold() bool {
	h, ok := d.main.(device.Holder)
	return ok && h.CanHold()
}

// SetText goes to the main device.
// EditText edits the text of the main device. A main device that only sets
// the whole text gets the edit as keys and text: it does not happen, as
// only atvremote is a main device.
func (d *Device) EditText(ctx context.Context, del int, insert string) error {
	if m, ok := d.main.(device.TextEditor); ok {
		return m.EditText(ctx, del, insert)
	}
	return fmt.Errorf("%s: no text edit", d.ID())
}

func (d *Device) SetText(ctx context.Context, text string) error {
	if m, ok := d.main.(device.Texter); ok {
		return m.SetText(ctx, text)
	}
	return fmt.Errorf("%s: no text", d.ID())
}

// SetPower goes to the main device.
func (d *Device) SetPower(ctx context.Context, on bool) error {
	if m, ok := d.main.(device.Powerer); ok {
		return m.SetPower(ctx, on)
	}
	return fmt.Errorf("%s: no power control", d.ID())
}

// Launch goes to the main device.
func (d *Device) Launch(ctx context.Context, target string) error {
	if m, ok := d.main.(device.Launcher); ok {
		return m.Launch(ctx, target)
	}
	return fmt.Errorf("%s: cannot open apps", d.ID())
}

// Media sends play-pause as a key on the fast path, and the other actions
// to the second device.
func (d *Device) Media(ctx context.Context, a device.Media) error {
	if a == device.MediaPlayPause {
		if k, ok := d.main.(device.Keyer); ok {
			return k.Key(ctx, device.KeyPlayPause, device.Tap)
		}
	}
	if m, ok := d.now.(device.Mediaer); ok {
		return m.Media(ctx, a)
	}
	return fmt.Errorf("%s: no playback control", d.ID())
}

// Seek goes to the second device, which knows the position.
func (d *Device) Seek(ctx context.Context, seconds float64) error {
	if m, ok := d.now.(device.Seeker); ok {
		return m.Seek(ctx, seconds)
	}
	return fmt.Errorf("%s: cannot seek", d.ID())
}
