package roon

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

// zone is a zone of com.roonlabs.transport:2 (the class Zone of
// node-roon-api-transport lib.js), with the fields that the Zone uses.
type zone struct {
	ZoneID      string      `json:"zone_id"`
	DisplayName string      `json:"display_name"`
	State       string      `json:"state"` // playing, paused, loading or stopped
	NowPlaying  *nowPlaying `json:"now_playing"`
	// Outputs are the outputs of the zone: more than one for a group of
	// zones, such as "Kitchen + 2".
	Outputs []output `json:"outputs"`
}

// output is an output of a zone. Volume is nil for an output with no
// volume control.
type output struct {
	OutputID    string  `json:"output_id"`
	DisplayName string  `json:"display_name"`
	Volume      *volume `json:"volume"`
}

// volume is the volume of an output. Type is "number", "db" or
// "incremental". An incremental volume has no value, min and max.
type volume struct {
	Type    string   `json:"type"`
	Min     float64  `json:"min"`
	Max     float64  `json:"max"`
	Value   *float64 `json:"value"`
	Step    float64  `json:"step"`
	IsMuted bool     `json:"is_muted"`
}

type lines struct {
	Line1 string `json:"line1"`
	Line2 string `json:"line2"`
	Line3 string `json:"line3"`
}

type nowPlaying struct {
	ImageKey     string  `json:"image_key"`
	Length       float64 `json:"length"`
	SeekPosition float64 `json:"seek_position"`
	OneLine      lines   `json:"one_line"`
	TwoLine      lines   `json:"two_line"`
	ThreeLine    lines   `json:"three_line"`
}

// zonesChanged is the body of the answers of subscribe_zones (the
// subscription of node-roon-api-transport lib.js). "Subscribed" has Zones.
// "Changed" has the other fields.
type zonesChanged struct {
	Zones        []zone   `json:"zones"`
	ZonesAdded   []zone   `json:"zones_added"`
	ZonesChanged []zone   `json:"zones_changed"`
	ZonesRemoved []string `json:"zones_removed"`
	SeekChanged  []struct {
		ZoneID       string   `json:"zone_id"`
		SeekPosition *float64 `json:"seek_position"`
	} `json:"zones_seek_changed"`
}

// seekSlack is the difference between the reported and the expected
// position that is a seek. A smaller difference does not call changed,
// because the phone moves the position from Since by itself.
const seekSlack = 2.0

// apply applies one answer of subscribe_zones to the zones, and calls
// changed when the state changes.
func (z *Zone) apply(ans *message) error {
	if ans.name != "Subscribed" && ans.name != "Changed" {
		if err := result(ans, nil); err != nil {
			return err
		}
		return fmt.Errorf("the Core answered %s %s", ans.verb, ans.name)
	}
	var b zonesChanged
	if len(ans.body) > 0 {
		if ans.contentType != "application/json" {
			return fmt.Errorf("the answer is %q, not JSON", ans.contentType)
		}
		if err := json.Unmarshal(ans.body, &b); err != nil {
			return err
		}
	}
	now := z.now()
	z.mu.Lock()
	if ans.name == "Subscribed" || z.zones == nil {
		z.zones = map[string]*zone{}
		z.seekAt = map[string]time.Time{}
	}
	put := func(zs []zone) {
		for i := range zs {
			zn := zs[i]
			z.zones[zn.ZoneID] = &zn
			z.seekAt[zn.ZoneID] = now
		}
	}
	put(b.Zones)
	put(b.ZonesAdded)
	put(b.ZonesChanged)
	for _, id := range b.ZonesRemoved {
		delete(z.zones, id)
		delete(z.seekAt, id)
	}
	for _, s := range b.SeekChanged {
		zn := z.zones[s.ZoneID]
		if zn == nil || zn.NowPlaying == nil || s.SeekPosition == nil {
			continue
		}
		zn.NowPlaying.SeekPosition = *s.SeekPosition
		z.seekAt[s.ZoneID] = now
	}
	old := z.state
	z.state = z.compute()
	notify := differ(old, z.state)
	// With no zone of the name, log the names that the Core has, once
	// for each set of names, so the setup can be fixed.
	var missing string
	if z.target() == nil {
		var names []string
		for _, zn := range z.zones {
			names = append(names, strconv.Quote(zn.DisplayName))
		}
		sort.Strings(names)
		if list := strings.Join(names, ", "); list != z.loggedZones {
			z.loggedZones = list
			missing = list
			if missing == "" {
				missing = "none"
			}
		}
	}
	z.mu.Unlock()
	if missing != "" {
		z.logf("roon: no zone named %q; the zones of the Core are: %s", z.zoneName, missing)
	}
	if notify {
		z.notify()
	}
	return nil
}

// differ tells whether the change from a to b must be sent to the phone.
// A position that moves as the time passes is not a change.
func differ(a, b device.State) bool {
	if a.Online != b.Online || a.Observed != b.Observed || a.Power != b.Power {
		return true
	}
	if (a.Volume == nil) != (b.Volume == nil) || (a.Volume != nil && *a.Volume != *b.Volume) {
		return true
	}
	if (a.Now == nil) != (b.Now == nil) {
		return true
	}
	if a.Now == nil {
		return false
	}
	na, nb := *a.Now, *b.Now
	expected := na.Position
	if na.Playing {
		expected += nb.Since.Sub(na.Since).Seconds()
	}
	if math.Abs(nb.Position-expected) > seekSlack {
		return true
	}
	na.Position, na.Since = 0, time.Time{}
	nb.Position, nb.Since = 0, time.Time{}
	return na != nb
}

// target returns the zone of the zone name, or nil. It is the zone whose
// display_name is the name; else a group named for it ("Home Audio + 2");
// else the zone with an output of the name, because a group takes the
// name of one of its outputs and changes when outputs join it. Among
// zones that match the same way, it is the zone with the smaller zone_id.
// The caller holds z.mu.
func (z *Zone) target() *zone {
	for _, match := range []func(*zone) bool{
		func(zn *zone) bool { return zn.DisplayName == z.zoneName },
		func(zn *zone) bool { return strings.HasPrefix(zn.DisplayName, z.zoneName+" + ") },
		func(zn *zone) bool {
			for _, o := range zn.Outputs {
				if o.DisplayName == z.zoneName {
					return true
				}
			}
			return false
		},
	} {
		var t *zone
		for _, zn := range z.zones {
			if match(zn) && (t == nil || zn.ZoneID < t.ZoneID) {
				t = zn
			}
		}
		if t != nil {
			return t
		}
	}
	return nil
}

// compute returns the state from the zones. The caller holds z.mu.
func (z *Zone) compute() device.State {
	s := device.State{Online: z.conn != nil}
	if !s.Online {
		return s
	}
	t := z.target()
	if t == nil {
		return s
	}
	// A Roon zone has no power. It is on when it exists.
	s.Observed, s.Power = true, device.PowerOn
	if np := t.NowPlaying; np != nil {
		artist, _, _ := strings.Cut(np.ThreeLine.Line2, " / ")
		n := &device.NowPlaying{
			Title:    np.ThreeLine.Line1,
			Subtitle: np.ThreeLine.Line2,
			Artist:   strings.TrimSpace(artist),
			Album:    np.ThreeLine.Line3,
			Playing:  t.State == "playing",
			Position: np.SeekPosition,
			Duration: np.Length,
			Since:    z.seekAt[t.ZoneID],
		}
		if n.Title == "" {
			n.Title = np.OneLine.Line1
		}
		if np.ImageKey != "" {
			n.Art = ArtPath(np.ImageKey)
		}
		s.Now = n
	}
	for _, o := range t.Outputs {
		if v := level(o.Volume); v != nil {
			s.Volume = v
			break
		}
	}
	return s
}

// ArtPath returns the path on the Armrest server of the image with the
// Roon image key.
func ArtPath(key string) string { return "/art/roon/" + url.PathEscape(key) }

// level maps the volume of an output to 0–100 with min and max. It returns
// nil for no volume, and for a volume with no value (incremental).
func level(v *volume) *device.Volume {
	if v == nil || v.Value == nil || v.Max <= v.Min {
		return nil
	}
	l := int(math.Round((*v.Value - v.Min) / (v.Max - v.Min) * 100))
	return &device.Volume{Level: max(0, min(100, l)), Muted: v.IsMuted}
}

// current returns the connection and a copy of the target zone. It returns
// ErrNotConnected or ErrNoZone at once when there is none.
func (z *Zone) current() (*mooConn, zone, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.conn == nil {
		return nil, zone{}, ErrNotConnected
	}
	t := z.target()
	if t == nil {
		return nil, zone{}, fmt.Errorf("%w: %q", ErrNoZone, z.zoneName)
	}
	return z.conn, *t, nil
}

// Media runs a transport control on the zone: play-pause, next or
// previous. It returns an error at once when the Zone is not connected.
func (z *Zone) Media(ctx context.Context, a device.Media) error {
	var control string
	switch a {
	case device.MediaPlayPause:
		control = "playpause"
	case device.MediaNext:
		control = "next"
	case device.MediaPrevious:
		control = "previous"
	default:
		return fmt.Errorf("roon: unknown media action %q", a)
	}
	_, t, err := z.current()
	if err != nil {
		return err
	}
	return z.do(ctx, svcTransport+"/control", map[string]string{"zone_or_output_id": t.ZoneID, "control": control}, nil)
}

// Seek moves to the position in seconds in the zone
// (com.roonlabs.transport:2/seek, how absolute).
func (z *Zone) Seek(ctx context.Context, seconds float64) error {
	_, t, err := z.current()
	if err != nil {
		return err
	}
	return z.do(ctx, svcTransport+"/seek", map[string]any{"zone_or_output_id": t.ZoneID, "how": "absolute", "seconds": int(seconds + 0.5)}, nil)
}

// volumeOutputs returns the outputs of the zone that have volume control.
func (z *Zone) volumeOutputs() ([]output, error) {
	_, t, err := z.current()
	if err != nil {
		return nil, err
	}
	var outs []output
	for _, o := range t.Outputs {
		if o.Volume != nil {
			outs = append(outs, o)
		}
	}
	if len(outs) == 0 {
		return nil, fmt.Errorf("roon: zone %q has no output with volume control", z.zoneName)
	}
	return outs, nil
}

// VolumeStep changes the volume of each output of the zone that has volume
// control by one step up or down (change_volume, how relative_step). It
// returns an error at once when the Zone is not connected.
func (z *Zone) VolumeStep(ctx context.Context, up bool) error {
	outs, err := z.volumeOutputs()
	if err != nil {
		return err
	}
	step := -1
	if up {
		step = 1
	}
	return z.eachOutput(ctx, outs, "change_volume", func(o output) map[string]any {
		return map[string]any{"output_id": o.OutputID, "how": "relative_step", "value": step}
	})
}

// eachOutput sends one request of the transport service to each output at
// the same time, and waits for all the answers. A zone of the whole home
// has an output for each room: one after the other, a change of volume
// waited for a round trip to the Core for each room before the next level
// could go. It returns the first error.
func (z *Zone) eachOutput(ctx context.Context, outs []output, name string, body func(o output) map[string]any) error {
	errs := make([]error, len(outs))
	var wg sync.WaitGroup
	for i, o := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := z.do(ctx, svcTransport+"/"+name, body(o), nil); err != nil {
				errs[i] = fmt.Errorf("roon: %s of %q: %w", name, o.DisplayName, err)
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// SetVolume sets the volume of the zone to level, 0 to 100, as the zone
// shows it (the first output with a volume). The other outputs of the zone
// move by the same amount, so the balance of the rooms stays (change_volume,
// how absolute). An output with an incremental volume gets one step.
func (z *Zone) SetVolume(ctx context.Context, level int) error {
	outs, err := z.volumeOutputs()
	if err != nil {
		return err
	}
	shown := -1
	for _, o := range outs {
		if v := level0(o.Volume); v >= 0 {
			shown = v
			break
		}
	}
	return z.eachOutput(ctx, outs, "change_volume", func(o output) map[string]any {
		v := o.Volume
		if own := level0(v); own >= 0 && shown >= 0 {
			to := max(0, min(100, own+level-shown))
			value := v.Min + float64(to)/100*(v.Max-v.Min)
			if v.Step > 0 {
				value = math.Round(value/v.Step) * v.Step
			}
			value = max(v.Min, min(v.Max, value))
			return map[string]any{"output_id": o.OutputID, "how": "absolute", "value": value}
		}
		step := 1
		if level < shown {
			step = -1
		}
		return map[string]any{"output_id": o.OutputID, "how": "relative_step", "value": step}
	})
}

// level0 is the level of the volume, 0 to 100, or -1 for none.
func level0(v *volume) int {
	if l := level(v); l != nil {
		return l.Level
	}
	return -1
}

// SetMute mutes or unmutes each output of the zone that has volume control
// (mute, how mute or unmute). It returns an error at once when the Zone is
// not connected.
func (z *Zone) SetMute(ctx context.Context, muted bool) error {
	outs, err := z.volumeOutputs()
	if err != nil {
		return err
	}
	how := "unmute"
	if muted {
		how = "mute"
	}
	return z.eachOutput(ctx, outs, "mute", func(o output) map[string]any {
		return map[string]any{"output_id": o.OutputID, "how": how}
	})
}

// Image returns the type and the bytes of the image with the Roon image
// key (get_image of node-roon-api-image lib.js). With w and h more than
// zero, the Core scales the image to fit w × h pixels. Else the image has
// its own size. The image is JPEG. Image returns an error at once when the
// Zone is not connected.
func (z *Zone) Image(ctx context.Context, key string, w, h int) (contentType string, data []byte, err error) {
	m := z.ready()
	if m == nil {
		return "", nil, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	body := map[string]any{"image_key": key, "format": "image/jpeg"}
	if w > 0 && h > 0 {
		body["scale"], body["width"], body["height"] = "fit", w, h
	}
	ans, err := m.call(ctx, svcImage+"/get_image", body)
	if err != nil {
		return "", nil, err
	}
	if ans.name != "Success" {
		return "", nil, result(ans, nil)
	}
	if len(ans.body) == 0 {
		return "", nil, fmt.Errorf("roon: get_image: no image for %q", key)
	}
	return ans.contentType, ans.body, nil
}
