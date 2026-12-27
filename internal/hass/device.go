package hass

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
)

// Key names of the remote entities of Home Assistant, by kind.
var keyPresets = map[string]map[device.Key]string{
	// The Android TV Remote integration (androidtv_remote).
	"tv-box": {
		device.KeyUp: "DPAD_UP", device.KeyDown: "DPAD_DOWN", device.KeyLeft: "DPAD_LEFT",
		device.KeyRight: "DPAD_RIGHT", device.KeySelect: "DPAD_CENTER", device.KeyBack: "BACK",
		device.KeyHome: "HOME", device.KeyMenu: "MENU", device.KeyPlayPause: "MEDIA_PLAY_PAUSE",
	},
	// The Xbox integration.
	"console": {
		device.KeyUp: "Up", device.KeyDown: "Down", device.KeyLeft: "Left", device.KeyRight: "Right",
		device.KeySelect: "A", device.KeyBack: "B", device.KeyHome: "Nexus", device.KeyMenu: "Menu",
	},
}

// Device is a device of the room on Home Assistant entities.
type Device struct {
	id  string
	cfg config.Device
	c   *Client
}

// NewDevice returns the device with id and its setup. It watches its
// entities on c.
func NewDevice(id string, cfg config.Device, c *Client) *Device {
	if cfg.Kind == "" {
		cfg.Kind = "tv-box"
	}
	return &Device{id: id, cfg: cfg, c: c}
}

// ID returns the id.
func (d *Device) ID() string { return d.id }

// Run watches the entities until ctx ends. The Client keeps the
// connection, so Run only registers the callback.
func (d *Device) Run(ctx context.Context, changed func()) {
	for _, e := range []string{d.cfg.MediaPlayer, d.cfg.Remote, d.cfg.NowPlayer} {
		if e != "" {
			d.c.Watch(e, changed)
		}
	}
	changed()
	<-ctx.Done()
}

// State maps the entities to the state of the device.
func (d *Device) State() device.State {
	var s device.State
	if !d.c.Online() {
		return s
	}
	main := d.cfg.MediaPlayer
	if main == "" {
		main = d.cfg.Remote
	}
	e, ok := d.c.Get(main)
	if !ok {
		return s
	}
	s.Online = e.State != "unavailable"
	s.Observed = e.State != "unavailable" && e.State != "unknown"
	switch e.State {
	case "off", "standby":
		s.Power = device.PowerOff
	case "unavailable", "unknown":
		s.Power = device.PowerUnknown
	default:
		s.Power = device.PowerOn
	}
	a := e.Attributes
	if src, ok := a["source"].(string); ok {
		s.Input = src
		for id, name := range d.cfg.Inputs {
			if name == src {
				s.Input = id
			}
		}
	}
	s.App, _ = a["app_name"].(string)
	if lvl, ok := a["volume_level"].(float64); ok {
		muted, _ := a["is_volume_muted"].(bool)
		s.Volume = &device.Volume{Level: int(lvl*100 + 0.5), Muted: muted}
	}
	s.Now = nowPlaying(e)
	if d.cfg.NowPlayer != "" && s.Power == device.PowerOn {
		if np, ok := d.c.Get(d.cfg.NowPlayer); ok {
			s.Now = nowPlaying(np)
			if app, _ := np.Attributes["app_name"].(string); app != "" {
				s.App = app
			}
		}
	}
	return s
}

// nowPlaying reads what plays now from a media_player entity, or nil.
func nowPlaying(e Entity) *device.NowPlaying {
	a := e.Attributes
	if title, _ := a["media_title"].(string); title != "" {
		n := &device.NowPlaying{Title: title, Playing: e.State == "playing"}
		for _, k := range []string{"media_artist", "media_series_title", "media_album_name"} {
			if v, _ := a[k].(string); v != "" {
				n.Subtitle = v
				break
			}
		}
		n.Position, _ = a["media_position"].(float64)
		n.Duration, _ = a["media_duration"].(float64)
		if at, _ := a["media_position_updated_at"].(string); at != "" {
			n.Since, _ = time.Parse(time.RFC3339Nano, at)
		}
		// A picture behind Home Assistant goes through the art proxy of the
		// server. A picture that is public on the internet, such as the
		// thumbnail of a YouTube video on a Cast entity, the phone loads
		// itself.
		switch pic, _ := a["entity_picture"].(string); {
		case strings.HasPrefix(pic, "/api/media_player_proxy/"):
			n.Art = "/art/hass?p=" + url.QueryEscape(pic)
		case strings.HasPrefix(pic, "https://"):
			n.Art = pic
		}
		return n
	}
	return nil
}

// CanHold is false: the remote entities of Home Assistant send a key with
// a fixed hold time, so the room repeats taps instead.
func (d *Device) CanHold() bool { return false }

// Key sends a key with remote.send_command, or play-pause with the media
// player when the remote has no such key.
func (d *Device) Key(ctx context.Context, k device.Key, p device.Press) error {
	if p == device.Up {
		return nil
	}
	name := d.cfg.Keys[string(k)]
	if name == "" {
		name = keyPresets[d.cfg.Kind][k]
	}
	if name == "" && k == device.KeyPlayPause && d.cfg.MediaPlayer != "" {
		return d.c.Service(ctx, "media_player", "media_play_pause", d.cfg.MediaPlayer, nil)
	}
	if name == "" {
		name = string(k)
	}
	if d.cfg.Remote == "" {
		return fmt.Errorf("%s: no remote entity", d.id)
	}
	return d.c.Service(ctx, "remote", "send_command", d.cfg.Remote, map[string]any{"command": name})
}

// SetPower turns the device on or off. It is not a toggle.
func (d *Device) SetPower(ctx context.Context, on bool) error {
	svc := "turn_off"
	if on {
		svc = "turn_on"
	}
	if d.cfg.MediaPlayer != "" {
		return d.c.Service(ctx, "media_player", svc, d.cfg.MediaPlayer, nil)
	}
	return d.c.Service(ctx, "remote", svc, d.cfg.Remote, nil)
}

// SetInput selects the source of the input id.
func (d *Device) SetInput(ctx context.Context, input string) error {
	name := d.cfg.Inputs[input]
	if name == "" {
		return fmt.Errorf("%s: no input %q", d.id, input)
	}
	return d.c.Service(ctx, "media_player", "select_source", d.cfg.MediaPlayer, map[string]any{"source": name})
}

// VolumeStep steps the volume.
func (d *Device) VolumeStep(ctx context.Context, up bool) error {
	svc := "volume_down"
	if up {
		svc = "volume_up"
	}
	return d.c.Service(ctx, "media_player", svc, d.cfg.MediaPlayer, nil)
}

// SetMute mutes or unmutes.
func (d *Device) SetMute(ctx context.Context, muted bool) error {
	return d.c.Service(ctx, "media_player", "volume_mute", d.cfg.MediaPlayer, map[string]any{"is_volume_muted": muted})
}

// Media controls playback.
func (d *Device) Media(ctx context.Context, a device.Media) error {
	svc := map[device.Media]string{
		device.MediaPlayPause: "media_play_pause", device.MediaNext: "media_next_track", device.MediaPrevious: "media_previous_track",
	}[a]
	if svc == "" || d.cfg.MediaPlayer == "" {
		return fmt.Errorf("%s: no playback control", d.id)
	}
	return d.c.Service(ctx, "media_player", svc, d.cfg.MediaPlayer, nil)
}
