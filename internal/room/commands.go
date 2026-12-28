package room

import (
	"context"
	"fmt"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

// hold is a key that a phone holds down.
type hold struct {
	dev, key string
	native   bool
	stop     chan struct{}
	deadline time.Time
}

// PadDevice returns the device id for an empty device in a command: the
// pad device of the active activity.
func (r *Room) PadDevice(id string) string {
	if id != "" {
		return id
	}
	if st := r.State(); st.Pad != nil {
		return st.Pad.Device
	}
	return ""
}

// Key sends a key. A phone sends tap, or down, hold (every 250 ms), and
// up. For a device that cannot hold a key, the room repeats taps while the
// key is down.
func (r *Room) Key(dev string, k device.Key, p string, done func(error)) {
	dev = r.PadDevice(dev)
	d, ok := r.devs[dev]
	if !ok {
		done(fmt.Errorf("no pad device"))
		return
	}
	if _, ok := d.(device.Keyer); !ok {
		done(fmt.Errorf("%s has no keys", dev))
		return
	}
	hk := dev + "/" + string(k)
	switch p {
	case "tap":
		r.doFresh(dev, staleKey, keyJob(k, device.Tap), done)
	case "down":
		r.startHold(dev, hk, k, done)
	case "hold":
		r.mu.Lock()
		if h := r.holds[hk]; h != nil {
			h.deadline = r.now().Add(holdTimeout)
		}
		r.mu.Unlock()
		done(nil)
	case "up":
		r.endHold(hk)
		done(nil)
	default:
		done(fmt.Errorf("unknown press %q", p))
	}
}

func keyJob(k device.Key, p device.Press) func(context.Context, device.Device) error {
	return func(ctx context.Context, d device.Device) error {
		return d.(device.Keyer).Key(ctx, k, p)
	}
}

func (r *Room) startHold(dev, hk string, k device.Key, done func(error)) {
	h0, _ := r.devs[dev].(device.Holder)
	native := h0 != nil && h0.CanHold()
	h := &hold{dev: dev, key: string(k), native: native, stop: make(chan struct{}), deadline: r.now().Add(holdTimeout)}
	r.mu.Lock()
	if old := r.holds[hk]; old != nil {
		close(old.stop)
	}
	r.holds[hk] = h
	r.mu.Unlock()
	if native {
		r.do(dev, keyJob(k, device.Down), done)
	} else {
		r.doFresh(dev, staleKey, keyJob(k, device.Tap), done)
	}
	go r.watchHold(hk, h, k)
}

// watchHold repeats the key of an emulated hold, and ends any hold when
// the phone stops sending hold messages.
func (r *Room) watchHold(hk string, h *hold, k device.Key) {
	tick := time.NewTicker(repeatEvery / 5)
	defer tick.Stop()
	nextRepeat := r.now().Add(repeatDelay)
	for {
		select {
		case <-h.stop:
			if h.native {
				r.do(h.dev, keyJob(k, device.Up), nil)
			}
			return
		case <-tick.C:
		}
		now := r.now()
		r.mu.Lock()
		expired := now.After(h.deadline)
		r.mu.Unlock()
		if expired {
			r.endHold(hk)
			continue
		}
		if !h.native && now.After(nextRepeat) {
			nextRepeat = now.Add(repeatEvery)
			// Skip a repeat when the queue is busy, so repeats never pile up.
			if len(r.queues[h.dev]) == 0 {
				r.doFresh(h.dev, staleKey, keyJob(k, device.Tap), nil)
			}
		}
	}
}

func (r *Room) endHold(hk string) {
	r.mu.Lock()
	h := r.holds[hk]
	delete(r.holds, hk)
	r.mu.Unlock()
	if h != nil {
		close(h.stop)
	}
}

// Text sets the text of the focused field of the device.
// The phone sends the whole text, and the change from the text it sent
// before: del characters deleted at the end, then ins added. A
// TextEditor gets only the change.
func (r *Room) Text(dev, text string, del int, ins string, done func(error)) {
	dev = r.PadDevice(dev)
	if _, ok := r.devs[dev].(device.Texter); !ok {
		done(fmt.Errorf("%q cannot take text", dev))
		return
	}
	r.do(dev, func(ctx context.Context, d device.Device) error {
		if e, ok := d.(device.TextEditor); ok {
			if del == 0 && ins == "" {
				return nil
			}
			return e.EditText(ctx, del, ins)
		}
		return d.(device.Texter).SetText(ctx, text)
	}, done)
}

// Volume changes the volume of the volume device: up, down, or mute (a
// toggle of the observed mute state).
func (r *Room) Volume(a string, done func(error)) {
	st := r.State()
	if st.Volume == nil {
		done(fmt.Errorf("no volume device"))
		return
	}
	muted := st.Volume.Muted
	r.do(st.Volume.Device, func(ctx context.Context, d device.Device) error {
		v, ok := d.(device.Volumer)
		if !ok {
			return fmt.Errorf("no volume")
		}
		switch a {
		case "up", "down":
			return v.VolumeStep(ctx, a == "up")
		case "mute":
			return v.SetMute(ctx, !muted)
		}
		return fmt.Errorf("unknown volume action %q", a)
	}, done)
}

// SetVolume sets the level of the volume device. The last level wins: a
// level that comes while a set waits or runs replaces the level of the
// next set, so a long press never leaves sets in the queue.
func (r *Room) SetVolume(level int, done func(error)) {
	st := r.State()
	if st.Volume == nil {
		done(fmt.Errorf("no volume device"))
		return
	}
	id := st.Volume.Device
	if _, ok := r.devs[id].(device.VolumeSetter); !ok {
		done(fmt.Errorf("%s does not set a level", id))
		return
	}
	level = max(0, min(st.Volume.Max, level))
	r.mu.Lock()
	r.vol[id] = level
	if r.volBusy[id] {
		r.mu.Unlock()
		done(nil)
		return
	}
	r.volBusy[id] = true
	r.mu.Unlock()
	r.setVolume(id, done)
}

// setVolume sends the level of r.vol[id], and again while it changes.
func (r *Room) setVolume(id string, done func(error)) {
	r.mu.Lock()
	level := r.vol[id]
	r.mu.Unlock()
	r.do(id, func(ctx context.Context, d device.Device) error {
		return d.(device.VolumeSetter).SetVolume(ctx, level)
	}, func(err error) {
		r.mu.Lock()
		again := r.vol[id] != level
		if !again {
			r.volBusy[id] = false
		}
		r.mu.Unlock()
		done(err)
		if again {
			r.setVolume(id, func(error) {})
		}
	})
}

// Media controls playback on the device that now shows.
func (r *Room) Media(a device.Media, done func(error)) {
	now := r.State().Now
	if now == nil {
		done(fmt.Errorf("nothing plays"))
		return
	}
	r.do(now.Device, func(ctx context.Context, d device.Device) error {
		if m, ok := d.(device.Mediaer); ok {
			return m.Media(ctx, a)
		}
		if k, ok := d.(device.Keyer); ok && a == device.MediaPlayPause {
			return k.Key(ctx, device.KeyPlayPause, device.Tap)
		}
		return fmt.Errorf("no playback control")
	}, done)
}

// Launch opens an app of a device. When the active activity does not use
// the device on its pad, it first starts the activity that does, so one
// tap on a tile turns the room on and opens the app.
func (r *Room) Launch(dev, appID string, done func(error)) {
	var target string
	for _, a := range r.cfg.Devices[dev].Apps {
		if a.ID == appID {
			target = a.Launch
		}
	}
	if target == "" {
		done(fmt.Errorf("no app %q on %q", appID, dev))
		return
	}
	r.LaunchLink(dev, target, done)
}

// LaunchLink opens a link or an app (as the Launch of an app in the
// setup) on dev, such as the link of a video. When the room is not in an
// activity with dev on the pad, it starts that activity first, and opens
// the link when the run ends.
func (r *Room) LaunchLink(dev, target string, done func(error)) {
	launch := func() {
		r.do(dev, func(ctx context.Context, d device.Device) error {
			if l, ok := d.(device.Launcher); ok {
				return l.Launch(ctx, target)
			}
			return fmt.Errorf("%s cannot open apps", r.label(dev))
		}, done)
	}
	act := r.activity(r.State().Activity)
	if act != nil && act.Pad == dev {
		launch()
		return
	}
	for _, a := range r.cfg.Activities {
		if a.Pad != dev {
			continue
		}
		if err := r.Start(a.ID); err != nil {
			done(err)
			return
		}
		// Open the app when the run ends, so the device is on.
		go func() {
			deadline := r.now().Add(2 * time.Minute)
			for r.now().Before(deadline) {
				r.mu.Lock()
				running, active := r.running, r.active
				r.mu.Unlock()
				if active != a.ID {
					done(fmt.Errorf("another activity started"))
					return
				}
				if !running {
					launch()
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			done(fmt.Errorf("%s did not start", a.Label))
		}()
		return
	}
	launch()
}

// Ensure starts the activity id when it is not the active one. It returns
// at once.
func (r *Room) Ensure(id string) error {
	if r.State().Activity == id {
		return nil
	}
	return r.Start(id)
}

// Seek moves the position of what plays on the device that now shows, in
// seconds from the start.
func (r *Room) Seek(seconds float64, done func(error)) {
	now := r.State().Now
	if now == nil {
		done(fmt.Errorf("nothing plays"))
		return
	}
	id := now.Device
	if seconds < 0 {
		seconds = 0
	}
	r.do(id, func(ctx context.Context, d device.Device) error {
		if s, ok := d.(device.Seeker); ok {
			return s.Seek(ctx, seconds)
		}
		return fmt.Errorf("%s cannot seek", r.label(id))
	}, done)
}

// PlayFrom plays the queue of the now-playing device from the item.
func (r *Room) PlayFrom(item string, done func(error)) {
	q := r.State().Queue
	if q == nil {
		done(fmt.Errorf("no queue"))
		return
	}
	id := q.Device
	r.do(id, func(ctx context.Context, d device.Device) error {
		if p, ok := d.(device.Queuer); ok {
			return p.PlayFrom(ctx, item)
		}
		return fmt.Errorf("%s has no queue", r.label(id))
	}, done)
}

// Control works a control by its observed state: it turns a light or a
// switch off when it is on, and on when it is not; it closes a cover that
// is open or opening, and opens it when it is not. A control is outside
// the activities: it never changes the activity or a device of the room.
func (r *Room) Control(id string, done func(error)) {
	if r.switcher == nil {
		done(fmt.Errorf("no controls"))
		return
	}
	for _, x := range r.cfg.Controls {
		if x.ID != id {
			continue
		}
		st := r.controlStatus(x)
		action := "on"
		switch {
		case x.Domain() == "cover" && (st == "open" || st == "opening"):
			action = "close"
		case x.Domain() == "cover":
			action = "open"
		case st == "on":
			action = "off"
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
			defer cancel()
			// All the entities at once: the blinds of a room move together.
			errs := make(chan error, len(x.All()))
			for _, e := range x.All() {
				go func() { errs <- r.switcher.Switch(ctx, e, action) }()
			}
			var first error
			for range x.All() {
				if err := <-errs; err != nil && first == nil {
					first = err
				}
			}
			done(first)
		}()
		return
	}
	done(fmt.Errorf("no control %q", id))
}

// Scene turns on a scene.
func (r *Room) Scene(id string, done func(error)) {
	if r.scener == nil {
		done(fmt.Errorf("no scenes"))
		return
	}
	for _, s := range r.cfg.Scenes {
		if s.ID == id {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
				defer cancel()
				done(r.scener.Scene(ctx, s.Entity))
			}()
			return
		}
	}
	done(fmt.Errorf("no scene %q", id))
}
