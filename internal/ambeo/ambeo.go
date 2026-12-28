// Package ambeo controls a Sennheiser AMBEO Soundbar Max over its local
// HTTP API ([[ambeo-adapter]]): power, input, volume, and mute, with the
// state that the soundbar reports.
//
// The API is the one of the web app of the soundbar, as pyambeo uses it:
//
//	GET /api/getData?path=<path>&roles=@all          {"value": {"i32_": 40}, ...}
//	GET /api/setData?path=<path>&roles=value&value={"type":"i32_","i32_":40}
//	GET /api/event/modifyQueue?subscribe=[{"path":...,"type":"itemWithValue"}]   "<queue id>"
//	GET /api/event/pollQueue?queueId=<id>&timeout=<ms>   [{"itemType":"update","path":...,"itemValue":{...}}]
//
// The soundbar pushes each change on the event queue, so the state comes
// without polling.
package ambeo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

// The paths of the Max.
const (
	pathVolume  = "player:volume"                // i32_, 0 to 100; the display shows half
	pathMute    = "settings:/mediaPlayer/mute"   // bool_
	pathPower   = "powermanager:target"          // powerTarget: {"target": "online" | "networkStandby" | ...}
	pathInput   = "espresso:audioInputID"        // i32_, see inputIDs
	pathStandby = "espresso:appRequestedStandby" // bool_ true: standby
	pathOnline  = "espresso:appRequestedOnline"  // bool_ true: on
)

// inputIDs are the values of espresso:audioInputID, by the input names
// that the setup file uses.
var inputIDs = map[string]int{
	"hdmi1": 0, "hdmi2": 1, "hdmi3": 2, "hdmiarc": 3, "bluetooth": 4,
	"googlecast": 5, "upnp": 6, "optical": 7, "aux": 8, "spotify": 9, "tidal": 14,
}

// InputID returns the id of an input name, such as "hdmi1".
func InputID(name string) (int, bool) {
	id, ok := inputIDs[strings.ToLower(strings.ReplaceAll(name, " ", ""))]
	return id, ok
}

// volumeStep is one step of the display: two steps of player:volume.
const volumeStep = 2

// Device is the soundbar.
type Device struct {
	id     string
	base   string // http://host/api
	inputs map[string]string
	logf   func(string, ...any)
	client *http.Client
	poll   *http.Client

	mu      sync.Mutex
	online  bool
	have    bool // the first full read is done
	power   string
	volume  int // 0 to 100
	muted   bool
	inputID int
	changed func()
}

// New returns the soundbar at address (a host, or host:port). inputs maps
// the input ids of the setup to the input names of the soundbar, such as
// shield: hdmi1.
func New(id, address string, inputs map[string]string, logf func(string, ...any)) *Device {
	return &Device{
		id: id, base: "http://" + address + "/api", inputs: inputs, logf: logf,
		client: &http.Client{Timeout: 3 * time.Second},
		poll:   &http.Client{Timeout: 35 * time.Second},
	}
}

// ID returns the id.
func (d *Device) ID() string { return d.id }

// State returns the state that the soundbar reported.
func (d *Device) State() device.State {
	d.mu.Lock()
	defer d.mu.Unlock()
	var s device.State
	s.Online = d.online
	if !d.online || !d.have {
		return s
	}
	s.Observed = true
	switch d.power {
	case "online":
		s.Power = device.PowerOn
	case "":
		s.Power = device.PowerUnknown
	default: // networkStandby, standby, ...
		s.Power = device.PowerOff
	}
	for id, name := range d.inputs {
		if v, ok := InputID(name); ok && v == d.inputID {
			s.Input = id
		}
	}
	if s.Input == "" {
		for name, v := range inputIDs {
			if v == d.inputID {
				s.Input = name
			}
		}
	}
	s.Volume = &device.Volume{Level: d.volume / volumeStep, Muted: d.muted, Max: 100 / volumeStep}
	return s
}

// Run reads the state, and then follows the event queue of the soundbar
// until ctx ends. On an error it marks the soundbar offline, and tries
// again.
func (d *Device) Run(ctx context.Context, changed func()) {
	d.mu.Lock()
	d.changed = changed
	d.mu.Unlock()
	changed()
	for ctx.Err() == nil {
		err := d.follow(ctx)
		if ctx.Err() != nil {
			return
		}
		d.setOnline(false)
		d.logf("ambeo: %s: %v; connecting again in 2s", d.id, err)
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

func (d *Device) setOnline(on bool) {
	d.mu.Lock()
	was := d.online
	d.online = on
	if !on {
		d.have = false
	}
	f := d.changed
	d.mu.Unlock()
	if was != on && f != nil {
		f()
	}
}

func (d *Device) notify() {
	d.mu.Lock()
	f := d.changed
	d.mu.Unlock()
	if f != nil {
		f()
	}
}

// follow reads all values once, and then applies the events of the queue.
func (d *Device) follow(ctx context.Context) error {
	paths := []string{pathVolume, pathMute, pathPower, pathInput}
	b, err := json.Marshal(func() []map[string]string {
		var s []map[string]string
		for _, p := range paths {
			s = append(s, map[string]string{"path": p, "type": "itemWithValue"})
		}
		return s
	}())
	if err != nil {
		return err
	}
	var queue string
	if err := d.get(ctx, d.client, "event/modifyQueue?subscribe="+url.QueryEscape(string(b)), &queue); err != nil {
		return fmt.Errorf("event queue: %w", err)
	}
	if queue == "" {
		return errors.New("event queue: no id")
	}
	// Read after the queue exists, so no change is lost between the two.
	for _, p := range paths {
		var v struct {
			Value map[string]json.RawMessage `json:"value"`
		}
		if err := d.get(ctx, d.client, "getData?path="+url.QueryEscape(p)+"&roles=@all", &v); err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		d.apply(p, v.Value)
	}
	d.mu.Lock()
	d.online, d.have = true, true
	d.mu.Unlock()
	d.notify()
	for ctx.Err() == nil {
		var events []struct {
			ItemType  string                     `json:"itemType"`
			Path      string                     `json:"path"`
			ItemValue map[string]json.RawMessage `json:"itemValue"`
		}
		err := d.get(ctx, d.poll, "event/pollQueue?queueId="+url.QueryEscape(queue)+"&timeout=30000", &events)
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() && ctx.Err() == nil {
			// The soundbar holds a poll until a change, sometimes longer
			// than its timeout: no change is not an error. Poll again on
			// the same queue, as pyambeo does.
			continue
		}
		if err != nil {
			return fmt.Errorf("event poll: %w", err)
		}
		n := 0
		for _, e := range events {
			if e.ItemType == "update" && e.ItemValue != nil {
				d.apply(e.Path, e.ItemValue)
				n++
			}
		}
		if n > 0 {
			d.notify()
		}
	}
	return ctx.Err()
}

// apply stores one value, in the form {"i32_": 40} or
// {"powerTarget": {"target": "online"}}.
func (d *Device) apply(path string, v map[string]json.RawMessage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch path {
	case pathVolume:
		var n int
		if json.Unmarshal(v["i32_"], &n) == nil {
			d.volume = n
		}
	case pathMute:
		var b bool
		if json.Unmarshal(v["bool_"], &b) == nil {
			d.muted = b
		}
	case pathPower:
		var t struct {
			Target string `json:"target"`
		}
		if json.Unmarshal(v["powerTarget"], &t) == nil && t.Target != "" {
			d.power = t.Target
		}
	case pathInput:
		var n int
		if json.Unmarshal(v["i32_"], &n) == nil {
			d.inputID = n
		}
	}
}

func (d *Device) get(ctx context.Context, c *http.Client, rel string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", d.base+"/"+rel, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}

// set writes a value, such as set(ctx, pathVolume, "i32_", 40).
func (d *Device) set(ctx context.Context, path, typ string, value any) error {
	b, err := json.Marshal(map[string]any{"type": typ, typ: value})
	if err != nil {
		return err
	}
	return d.get(ctx, d.client, "setData?path="+url.QueryEscape(path)+"&roles=value&value="+url.QueryEscape(string(b)), nil)
}

func (d *Device) ready() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.online || !d.have {
		return errors.New("ambeo: the soundbar is offline")
	}
	return nil
}

// SetPower wakes the soundbar or puts it in standby.
func (d *Device) SetPower(ctx context.Context, on bool) error {
	if on {
		return d.set(ctx, pathOnline, "bool_", true)
	}
	return d.set(ctx, pathStandby, "bool_", true)
}

// SetInput selects the input of a setup input id, such as shield.
func (d *Device) SetInput(ctx context.Context, input string) error {
	name := d.inputs[input]
	if name == "" {
		name = input
	}
	id, ok := InputID(name)
	if !ok {
		return fmt.Errorf("ambeo: no input %q", name)
	}
	return d.set(ctx, pathInput, "i32_", id)
}

// VolumeStep changes the volume by one step of the display. The new level
// shows at once, so fast presses add up; the event of the soundbar then
// confirms it.
func (d *Device) VolumeStep(ctx context.Context, up bool) error {
	if err := d.ready(); err != nil {
		return err
	}
	d.mu.Lock()
	v := d.volume
	if up {
		v += volumeStep
	} else {
		v -= volumeStep
	}
	v = max(0, min(100, v))
	d.volume = v
	d.mu.Unlock()
	d.notify()
	return d.set(ctx, pathVolume, "i32_", v)
}

// SetVolume sets the level, as the display shows it (0 to 50; player:volume
// is twice that). It shows at once; the event of the soundbar then
// confirms it.
func (d *Device) SetVolume(ctx context.Context, level int) error {
	if err := d.ready(); err != nil {
		return err
	}
	v := max(0, min(100, level*volumeStep))
	d.mu.Lock()
	d.volume = v
	d.mu.Unlock()
	d.notify()
	return d.set(ctx, pathVolume, "i32_", v)
}

// SetMute mutes or unmutes.
func (d *Device) SetMute(ctx context.Context, muted bool) error {
	if err := d.ready(); err != nil {
		return err
	}
	return d.set(ctx, pathMute, "bool_", muted)
}

// String is for logs.
func (d *Device) String() string { return "ambeo " + d.id + " " + strconv.Quote(d.base) }
