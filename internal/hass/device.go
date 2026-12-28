package hass

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/jellyfin"
	"github.com/runewake2/armrest/internal/youtube"
)

// Key names of the remote entities of Home Assistant, by kind.
var keyPresets = map[string]map[device.Key]string{
	// The Android TV Remote integration (androidtv_remote).
	"tv-box": {
		device.KeyUp: "DPAD_UP", device.KeyDown: "DPAD_DOWN", device.KeyLeft: "DPAD_LEFT",
		device.KeyRight: "DPAD_RIGHT", device.KeySelect: "DPAD_CENTER", device.KeyBack: "BACK",
		device.KeyHome: "HOME", device.KeyMenu: "MENU", device.KeyPlayPause: "MEDIA_PLAY_PAUSE",
		device.KeyCaptions: "CAPTIONS", device.KeyEnter: "ENTER",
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

	mu          sync.Mutex
	loggedTitle string // the title of the last logPicture line
	changed     func() // from Run

	// yt finds the thumbnail of a YouTube video that has no picture. Nil
	// finds none.
	yt *youtube.Finder
	jf *jellyfin.Watcher
}

// SetYouTube sets the finder of YouTube thumbnails. Call it before Run.
func (d *Device) SetYouTube(f *youtube.Finder) { d.yt = f }

// SetJellyfin sets the watcher of the Jellyfin client of the device:
// while it plays, what plays comes from Jellyfin, and a seek goes to it.
// Call it before Run.
func (d *Device) SetJellyfin(w *jellyfin.Watcher) { d.jf = w }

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
	d.mu.Lock()
	d.changed = changed
	d.mu.Unlock()
	if d.jf != nil {
		d.jf.Watch(changed)
	}
	for _, e := range []string{d.cfg.MediaPlayer, d.cfg.Remote, d.cfg.NowPlayer} {
		if e != "" {
			d.c.Watch(e, changed)
		}
	}
	changed()
	<-ctx.Done()
}

// State maps the entities to the state of the device. While the Jellyfin
// client of the device plays, what plays comes from Jellyfin: the device
// plays, so it is on, whatever Cast says.
func (d *Device) State() device.State {
	s := d.entityState()
	if n := d.jf.Now(); n != nil {
		s.Now, s.Online = n, true
	}
	return s
}

func (d *Device) entityState() device.State {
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
			d.findArt(np, s.Now)
			d.logPicture(np)
			if app, _ := np.Attributes["app_name"].(string); app != "" {
				s.App = app
			}
		}
	}
	return s
}

// findArt fills the art of a YouTube video with no picture from the
// finder: the search runs once for each video, and the state changes when
// it ends.
func (d *Device) findArt(e Entity, n *device.NowPlaying) {
	if d.yt == nil || n == nil || n.Art != "" {
		return
	}
	if app, _ := e.Attributes["app_name"].(string); !strings.Contains(strings.ToLower(app), "youtube") {
		return
	}
	d.mu.Lock()
	changed := d.changed
	d.mu.Unlock()
	if u, ok := d.yt.Thumb(n.Title, n.Subtitle, changed); ok {
		n.Art = u
	}
}

// logPicture logs, once for each title, a picture that artURL does not
// use, to learn its form.
func (d *Device) logPicture(e Entity) {
	title, _ := e.Attributes["media_title"].(string)
	if title == "" || artURL(e.Attributes) != "" || d.yt != nil {
		return
	}
	d.mu.Lock()
	seen := d.loggedTitle == title
	d.loggedTitle = title
	d.mu.Unlock()
	if !seen {
		pic, _ := e.Attributes["entity_picture"].(string)
		local, _ := e.Attributes["entity_picture_local"].(string)
		app, _ := e.Attributes["app_name"].(string)
		appID, _ := e.Attributes["app_id"].(string)
		id, _ := e.Attributes["media_content_id"].(string)
		kind, _ := e.Attributes["media_content_type"].(string)
		hint := ""
		if strings.EqualFold(app, "youtube") {
			hint = " (no YouTube key: set it for the thumbnails of YouTube)"
		}
		d.c.logf("hass: %s: no picture for %q%s: entity_picture=%.120q entity_picture_local=%.120q app_name=%q app_id=%q media_content_id=%.120q media_content_type=%q", d.id, title, hint, pic, local, app, appID, id, kind)
	}
}

// artURL is the URL of the picture of what plays now, for the phone, or
// "". A picture is entity_picture_local (a path behind Home Assistant) or
// entity_picture (that path, or the URL of the picture on the internet).
func artURL(a map[string]any) string {
	for _, k := range []string{"entity_picture", "entity_picture_local"} {
		pic, _ := a[k].(string)
		switch {
		case strings.HasPrefix(pic, "/api/media_player_proxy/"):
			return "/art/hass?p=" + url.QueryEscape(pic)
		case strings.HasPrefix(pic, "https://"):
			return pic
		case strings.HasPrefix(pic, "http://"):
			// The page is HTTPS, so the phone does not load an http picture.
			// The picture hosts of the streaming apps also serve HTTPS.
			return "https://" + strings.TrimPrefix(pic, "http://")
		}
	}
	// YouTube through Cast gives no picture, but its media_content_id has
	// the id of the video, and YouTube serves a thumbnail for each id.
	if id := youTubeVideo(a); id != "" {
		return "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	}
	return ""
}

// youTubeVideo is the id of the YouTube video of the attributes, or "".
// media_content_id is the id, or a link to the video (watch?v=, youtu.be/,
// /shorts/, /embed/). A bare id counts only when the app is YouTube.
func youTubeVideo(a map[string]any) string {
	cid, _ := a["media_content_id"].(string)
	cid = strings.TrimSpace(cid)
	if u, err := url.Parse(cid); err == nil && u.Host != "" {
		host := strings.TrimPrefix(u.Hostname(), "www.")
		var id string
		switch {
		case host == "youtu.be":
			id = strings.Trim(u.Path, "/")
		case strings.HasSuffix(host, "youtube.com"):
			id = u.Query().Get("v")
			for _, p := range []string{"/shorts/", "/embed/", "/live/"} {
				if rest, ok := strings.CutPrefix(u.Path, p); ok {
					id = strings.Trim(rest, "/")
				}
			}
		}
		if youTubeID.MatchString(id) {
			return id
		}
		return ""
	}
	app, _ := a["app_name"].(string)
	appID, _ := a["app_id"].(string)
	if (strings.Contains(strings.ToLower(app), "youtube") || appID == youTubeCastApp) && youTubeID.MatchString(cid) {
		return cid
	}
	return ""
}

// youTubeCastApp is the Cast app id of YouTube.
const youTubeCastApp = "233637DE"

// youTubeID is the form of the id of a YouTube video.
var youTubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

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
		n.Art = artURL(a)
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
		return d.c.Fire(ctx, "media_player", "media_play_pause", d.cfg.MediaPlayer, nil)
	}
	if name == "" {
		name = string(k)
	}
	if d.cfg.Remote == "" {
		return fmt.Errorf("%s: no remote entity", d.id)
	}
	// delay_secs 0: the Android TV Remote integration sleeps delay_secs
	// (0.4 s when not given) after each key before the call ends, and the
	// command queue waits for the end, so each key held up the next one.
	return d.c.Fire(ctx, "remote", "send_command", d.cfg.Remote, map[string]any{"command": name, "delay_secs": 0})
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
	return d.c.Fire(ctx, "media_player", svc, d.cfg.MediaPlayer, nil)
}

// SetVolume sets the level (volume_set).
func (d *Device) SetVolume(ctx context.Context, level int) error {
	return d.c.Fire(ctx, "media_player", "volume_set", d.cfg.MediaPlayer, map[string]any{"volume_level": float64(max(0, min(100, level))) / 100})
}

// SetMute mutes or unmutes.
func (d *Device) SetMute(ctx context.Context, muted bool) error {
	return d.c.Service(ctx, "media_player", "volume_mute", d.cfg.MediaPlayer, map[string]any{"is_volume_muted": muted})
}

// Media controls playback.
// Launch opens an app (a package name) or a link. The Android TV Remote
// integration opens it with remote.turn_on and an activity.
func (d *Device) Launch(ctx context.Context, target string) error {
	if d.cfg.Remote != "" {
		return d.c.Service(ctx, "remote", "turn_on", d.cfg.Remote, map[string]any{"activity": target})
	}
	if d.cfg.MediaPlayer == "" {
		return fmt.Errorf("%s: no entity to open an app", d.id)
	}
	kind := "app"
	if strings.Contains(target, "://") {
		kind = "url"
	}
	return d.c.Service(ctx, "media_player", "play_media", d.cfg.MediaPlayer, map[string]any{"media_content_type": kind, "media_content_id": target})
}

// Seek moves the position, on the now_player entity when there is one:
// it is the entity that knows the position.
func (d *Device) Seek(ctx context.Context, seconds float64) error {
	if d.jf.Playing() {
		return d.jf.Seek(ctx, seconds)
	}
	e := d.cfg.NowPlayer
	if e == "" {
		e = d.cfg.MediaPlayer
	}
	if e == "" {
		return fmt.Errorf("%s: no media player to seek", d.id)
	}
	return d.c.Service(ctx, "media_player", "media_seek", e, map[string]any{"seek_position": seconds})
}

func (d *Device) Media(ctx context.Context, a device.Media) error {
	svc := map[device.Media]string{
		device.MediaPlayPause: "media_play_pause", device.MediaNext: "media_next_track", device.MediaPrevious: "media_previous_track",
	}[a]
	if svc == "" || d.cfg.MediaPlayer == "" {
		return fmt.Errorf("%s: no playback control", d.id)
	}
	return d.c.Service(ctx, "media_player", svc, d.cfg.MediaPlayer, nil)
}
