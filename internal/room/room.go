// Package room keeps the state of the room, runs the commands of the
// phones on the devices, and runs the activities ([[activities]]).
package room

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
)

// Times of the hold emulation and the command queue.
const (
	// repeatDelay is the time from a key down to the first repeat, for a
	// device that cannot hold a key.
	repeatDelay = 400 * time.Millisecond
	// repeatEvery is the time between two repeats.
	repeatEvery = 125 * time.Millisecond
	// holdTimeout ends a hold when the phone sends no hold or up message.
	holdTimeout = 600 * time.Millisecond
	// commandTimeout is the most time of one command to a device.
	commandTimeout = 5 * time.Second
	// slowCommand is the time from a press to the end of its command above
	// which the room logs the command ([[vision#Latency budget]]).
	slowCommand = 150 * time.Millisecond
	// staleKey is the most time that a D-pad tap waits in the queue. A move
	// that comes later than this surprises the person more than a move
	// that does not come.
	staleKey = 600 * time.Millisecond
	// defaultPowerTimeout is the most time from a power command to the
	// observed power state.
	defaultPowerTimeout = 20 * time.Second
	queueSize           = 64
)

// ErrBusy tells that the queue of a device is full.
var ErrBusy = errors.New("room: the device has too many commands waiting")

// ErrStale tells that a key press waited too long in the queue, and the
// room did not send it.
var ErrStale = errors.New("room: the device was slow, so a late key press was not sent")

// Room is the media room.
type Room struct {
	cfg    *config.Config
	devs   map[string]device.Device
	order  []string // device ids, sorted by label
	scener device.Scener
	// switcher works the controls; it is the scener when the scener can.
	switcher device.Switcher
	logf     func(string, ...any)
	now      func() time.Time

	// handGrace and watchEvery are handGrace and watchEvery; tests make them short.
	handGrace, watchEvery time.Duration

	queues map[string]chan func(context.Context)

	mu       sync.Mutex
	active   string
	running  bool
	progress []Step
	cancel   context.CancelFunc
	holds    map[string]*hold
	subs     map[chan struct{}]bool
	// vol is the level to set on each volume device, and volBusy tells
	// that a set is in its queue: presses while it is busy only change
	// the level, so the last level wins.
	vol     map[string]int
	volBusy map[string]bool
}

// New returns a room with the devices, by device id. scener can be nil.
func New(cfg *config.Config, devs map[string]device.Device, scener device.Scener, logf func(string, ...any)) *Room {
	if logf == nil {
		logf = log.Printf
	}
	r := &Room{
		vol: map[string]int{}, volBusy: map[string]bool{},
		cfg: cfg, devs: devs, scener: scener, logf: logf, now: time.Now,
		handGrace: handGrace, watchEvery: watchEvery,
		queues: map[string]chan func(context.Context){},
		holds:  map[string]*hold{},
		subs:   map[chan struct{}]bool{},
	}
	for id := range devs {
		r.order = append(r.order, id)
		r.queues[id] = make(chan func(context.Context), queueSize)
	}
	sort.Slice(r.order, func(i, j int) bool {
		return cfg.Devices[r.order[i]].Label < cfg.Devices[r.order[j]].Label
	})
	if sw, ok := scener.(device.Switcher); ok {
		r.switcher = sw
		for _, x := range cfg.Controls {
			for _, e := range x.All() {
				sw.Watch(e, r.changed)
			}
		}
	}
	return r
}

// Run runs the devices and the command queues until ctx ends.
func (r *Room) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for id, d := range r.devs {
		wg.Add(2)
		go func() { defer wg.Done(); d.Run(ctx, r.changed) }()
		go func() { defer wg.Done(); r.runQueue(ctx, r.queues[id]) }()
	}
	wg.Add(1)
	go func() { defer wg.Done(); r.watch(ctx) }()
	r.changed()
	wg.Wait()
}

func (r *Room) runQueue(ctx context.Context, q chan func(context.Context)) {
	for {
		select {
		case <-ctx.Done():
			return
		case f := <-q:
			f(ctx)
		}
	}
}

// do runs f on the queue of the device. Commands to one device run in
// order. done gets the result; it can be nil.
func (r *Room) do(id string, f func(ctx context.Context, d device.Device) error, done func(error)) {
	r.doFresh(id, 0, f, done)
}

// doFresh is do for a command that is useless when it is late, such as a
// D-pad tap: when it waited in the queue longer than maxWait, it is dropped
// with ErrStale. A zero maxWait never drops. A command that is slow is
// logged with the time in the queue and the time on the device.
func (r *Room) doFresh(id string, maxWait time.Duration, f func(ctx context.Context, d device.Device) error, done func(error)) {
	d, ok := r.devs[id]
	if !ok {
		if done != nil {
			done(fmt.Errorf("no device %q", id))
		}
		return
	}
	queued := r.now()
	job := func(ctx context.Context) {
		start := r.now()
		waited := start.Sub(queued)
		if maxWait > 0 && waited > maxWait {
			r.logf("room: %s: dropped a command that waited %v", id, waited.Round(time.Millisecond))
			if done != nil {
				done(ErrStale)
			}
			return
		}
		ctx, cancel := context.WithTimeout(ctx, commandTimeout)
		defer cancel()
		err := f(ctx, d)
		if took := r.now().Sub(start); waited+took > slowCommand {
			r.logf("room: %s: slow command: waited %v, took %v", id, waited.Round(time.Millisecond), took.Round(time.Millisecond))
		}
		if err != nil {
			r.logf("room: %s: %v", id, err)
		}
		if done != nil {
			done(err)
		}
	}
	select {
	case r.queues[id] <- job:
	default:
		if done != nil {
			done(ErrBusy)
		}
	}
}

// Subscribe returns a channel that gets a value after changes of the
// state, and a function that ends the subscription. Changes that come
// fast are merged into one value.
func (r *Room) Subscribe() (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	r.mu.Lock()
	r.subs[c] = true
	r.mu.Unlock()
	return c, func() {
		r.mu.Lock()
		delete(r.subs, c)
		r.mu.Unlock()
	}
}

func (r *Room) changed() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// activity returns the activity with id, including off.
func (r *Room) activity(id string) *config.Activity {
	if id == config.OffID {
		return r.cfg.OffActivity()
	}
	return r.cfg.Activity(id)
}

// State returns the state of the room.
func (r *Room) State() State {
	r.mu.Lock()
	active, running := r.active, r.running
	progress := append([]Step(nil), r.progress...)
	r.mu.Unlock()

	st := State{Room: r.cfg.Room.ID, Label: r.cfg.Room.Label, Accent: r.cfg.Accent, Running: running, Progress: progress}
	states := map[string]device.State{}
	for _, id := range r.order {
		s := r.devs[id].State()
		s.App = r.appLabel(id, s.App)
		states[id] = s
		st.Devices = append(st.Devices, DevInfo{ID: id, Label: r.label(id), State: s})
	}
	for _, a := range r.cfg.Activities {
		st.Activities = append(st.Activities, Activity{ID: a.ID, Label: a.Label, Hint: a.Hint, Kind: a.Kind, Pad: a.Pad != ""})
	}
	for _, s := range r.cfg.Scenes {
		st.Scenes = append(st.Scenes, Scene{ID: s.ID, Label: s.Label})
	}
	for _, x := range r.cfg.Controls {
		c := Control{ID: x.ID, Label: x.Label, Icon: x.Icon}
		c.Kind = x.Domain()
		c.State = r.controlStatus(x)
		st.Controls = append(st.Controls, c)
	}
	for _, id := range r.order {
		for _, a := range r.cfg.Devices[id].Apps {
			st.Apps = append(st.Apps, App{Device: id, ID: a.ID, Label: a.Label, Color: a.Color, Icon: a.Icon})
		}
	}
	if active == "" && !running {
		active = r.infer(states)
	}
	st.Activity = active
	act := r.activity(active)
	if act != nil {
		st.Kind = act.Kind
		st.Match = matches(act, states)
	}
	if act != nil && act.Pad != "" {
		s := states[act.Pad]
		_, text := r.devs[act.Pad].(device.Texter)
		st.Pad = &PadInfo{Device: act.Pad, Label: r.label(act.Pad), Text: text, Online: s.Online, Field: s.TextField, Asks: s.TextAsks}
	}
	if id := r.volumeDevice(act, states); id != "" {
		s := states[id]
		_, settable := r.devs[id].(device.VolumeSetter)
		vmax := s.Volume.Max
		if vmax <= 0 {
			vmax = 100
		}
		st.Volume = &VolumeInfo{Device: id, Label: r.label(id), Level: s.Volume.Level, Muted: s.Volume.Muted, Observed: s.Observed, Settable: settable, Max: vmax}
	}
	if id := r.nowDevice(act, states); id != "" {
		s := states[id]
		n := &NowInfo{Device: id, Label: r.label(id), App: s.App}
		if s.Now != nil {
			n.NowPlaying = *s.Now
		}
		st.Now = n
		if q, ok := r.devs[id].(device.Queuer); ok {
			if items := q.Queue(); len(items) > 0 {
				st.Queue = &QueueInfo{Device: id, Items: items}
			}
		}
	}
	return st
}

// nowDevice is the device that now shows: the now-playing device of the
// activity when it has something; else a device that plays, such as Roon
// started from its own app while the Shield is on; else a device with
// something paused; else the now-playing device of the activity, for its
// app. Empty is nothing.
func (r *Room) nowDevice(act *config.Activity, states map[string]device.State) string {
	own := ""
	if act != nil {
		own = act.Now
	}
	if own != "" && states[own].Now != nil {
		return own
	}
	for _, want := range []bool{true, false} {
		for _, id := range r.order {
			if n := states[id].Now; n != nil && n.Playing == want && states[id].Online {
				return id
			}
		}
	}
	if own != "" && states[own].App != "" {
		return own
	}
	return ""
}

func (r *Room) label(id string) string { return r.cfg.Devices[id].Label }

// controlStatus is the state of a control from the states of its
// entities: a cover that moves is opening or closing, a cover is open when
// one is open, and closed when all are closed; a light is on when one is
// on. Empty is not known.
func (r *Room) controlStatus(x config.Control) string {
	if r.switcher == nil {
		return ""
	}
	seen := map[string]bool{}
	for _, e := range x.All() {
		if st := r.switcher.Status(e); st != "" {
			seen[st] = true
		}
	}
	for _, st := range []string{"opening", "closing", "open", "on"} {
		if seen[st] {
			return st
		}
	}
	for _, st := range []string{"closed", "off"} {
		if seen[st] {
			return st
		}
	}
	return ""
}

// appLabel is the label of the app tile of the device for app (a package
// name, from Package or else Launch), or app itself: the Shield reports packages, such as
// com.crunchyroll.crunchyroid.
func (r *Room) appLabel(dev, app string) string {
	for _, a := range r.cfg.Devices[dev].Apps {
		if a.Package == app || a.Launch == app {
			return a.Label
		}
	}
	return app
}

// volumeDevice is the volume device of the activity, or else the first
// device that is on and has a volume.
func (r *Room) volumeDevice(act *config.Activity, states map[string]device.State) string {
	if act != nil && act.Volume != "" && states[act.Volume].Volume != nil {
		return act.Volume
	}
	for _, id := range r.order {
		s := states[id]
		if _, ok := r.devs[id].(device.Volumer); ok && s.Volume != nil && isOn(s.Power) {
			return id
		}
	}
	return ""
}

// infer finds the activity that matches the observed state, when the
// server did not start one (for example after a restart).
func (r *Room) infer(states map[string]device.State) string {
	for _, a := range r.cfg.Activities {
		if matches(&a, states) && hasPowerOn(&a) {
			return a.ID
		}
	}
	if matches(r.cfg.OffActivity(), states) {
		return config.OffID
	}
	return ""
}

func hasPowerOn(a *config.Activity) bool {
	for _, t := range a.Target {
		if t.Power == "on" {
			return true
		}
	}
	return false
}

func isOn(p device.Power) bool { return p == device.PowerOn || p == device.PowerWarming }

// powerMatches tells that the power state p is the target. A device that
// warms up counts as on; a device that cools down counts as off.
func powerMatches(p device.Power, on bool) bool {
	if on {
		return p == device.PowerOn || p == device.PowerWarming
	}
	return p == device.PowerOff || p == device.PowerCooling
}

// matches tells that every observed device is at its target. A device
// with an assumed or unknown state does not count against the match.
func matches(a *config.Activity, states map[string]device.State) bool {
	for id, t := range a.Target {
		s, ok := states[id]
		if !ok || !s.Observed || !s.Online || s.Power == device.PowerUnknown {
			continue
		}
		if t.Power != "" && !powerMatches(s.Power, t.Power == "on") {
			return false
		}
		if t.Input != "" && isOn(s.Power) && s.Input != "" && s.Input != t.Input {
			return false
		}
	}
	return true
}
