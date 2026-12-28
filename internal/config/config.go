// Package config reads and checks the setup file of Armrest.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the whole setup file.
type Config struct {
	Room       Room              `yaml:"room"`
	Hass       *Hass             `yaml:"hass,omitempty"`
	YouTube    *YouTube          `yaml:"youtube,omitempty"`
	Jellyfin   *Jellyfin         `yaml:"jellyfin,omitempty"`
	Devices    map[string]Device `yaml:"devices"`
	Scenes     []Scene           `yaml:"scenes,omitempty"`
	Controls   []Control         `yaml:"controls,omitempty"`
	Activities []Activity        `yaml:"activities"`
	// Search is the sources of search, in the order of the page ([[search]]).
	Search []Search `yaml:"search,omitempty"`
	// Accent is the accent color of the UI, such as "#ff0097".
	Accent string `yaml:"accent,omitempty"`
}

// SearchSources are the kinds of sources of search. A new service is a
// new kind here and a new search.Source.
var SearchSources = []string{"jellyfin", "roon", "youtube", "fake"}

// Search is a source of search, and where its results play.
type Search struct {
	// Source is the kind: jellyfin, roon, youtube (or fake, in a demo).
	Source string `yaml:"source"`
	// ID names the source in the results; empty is the source.
	ID string `yaml:"id,omitempty"`
	// Label is the name of its group on the page, such as "watch".
	Label string `yaml:"label,omitempty"`
	// Device is the device where the results play: the Roon zone for
	// roon, the device that opens the app or the link for the others.
	Device string `yaml:"device"`
	// App is the app of Device that opens before a result plays (the
	// client of Jellyfin), by its id.
	App string `yaml:"app,omitempty"`
	// Activity starts before a result plays, when it is not on. Empty is
	// the activity with Device on the pad.
	Activity string `yaml:"activity,omitempty"`
}

// Room names the room.
type Room struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
}

// Hass is the connection to Home Assistant.
type Hass struct {
	URL string `yaml:"url"`
	// TokenEnv is the environment variable with the long-lived token.
	TokenEnv string `yaml:"token_env"`
}

// Jellyfin is the Jellyfin server, for what plays on a Jellyfin client of
// a device (Moonfin on the Shield): the title, the position, and the art.
type Jellyfin struct {
	URL string `yaml:"url"`
	// KeyEnv is the environment variable with the API key.
	KeyEnv string `yaml:"key_env"`
	// Device is the id of the device of the room that runs the client.
	Device string `yaml:"device"`
	// Match is a part of the device name or the client name of the
	// session in Jellyfin, such as "SHIELD"; empty is any session.
	Match string `yaml:"match,omitempty"`
}

// YouTube is the YouTube Data API, to find the thumbnail of a video that
// Cast gives with no picture.
type YouTube struct {
	// KeyEnv is the environment variable with the API key.
	KeyEnv string `yaml:"key_env"`
}

// Device is one device of the room.
type Device struct {
	Label string `yaml:"label"`
	// Adapter is hass, atvremote, roon, ambeo, or fake.
	Adapter string `yaml:"adapter"`
	// Kind tells the fake adapter what to simulate, and gives the default
	// key names: tv-box, console, projector, soundbar, music.
	Kind string `yaml:"kind,omitempty"`

	// For hass.
	MediaPlayer string `yaml:"media_player,omitempty"`
	Remote      string `yaml:"remote,omitempty"`
	// NowPlayer is a second media_player for what plays now, such as the
	// Cast entity of an Android TV device, which has the title and the
	// position that the Android TV Remote entity does not have. An
	// atvremote device can have one too: keys go on the LAN, and what plays
	// now comes from Home Assistant.
	NowPlayer string            `yaml:"now_player,omitempty"`
	Keys      map[string]string `yaml:"keys,omitempty"`
	// Inputs maps an input id of the setup to the source name of the device.
	Inputs map[string]string `yaml:"inputs,omitempty"`

	// For atvremote, roon and ambeo. For ambeo, Inputs maps to the input
	// names of the soundbar, such as hdmi1.
	Address string `yaml:"address,omitempty"`
	Zone    string `yaml:"zone,omitempty"`

	// Apps are the app tiles of the device on the apps page.
	Apps []App `yaml:"apps,omitempty"`

	// PowerTimeout is the most time from a power command to the observed
	// state. Zero is 20 s.
	PowerTimeout Duration `yaml:"power_timeout,omitempty"`
}

// Scene is a scene of the room.
type Scene struct {
	ID     string `yaml:"id"`
	Label  string `yaml:"label"`
	Entity string `yaml:"entity"`
}

// Control is a light, a switch or a cover (such as blinds) in Home
// Assistant, or a set of them of one domain, such as all the blinds of a
// room. A tap on its tile turns it on or off, or opens or closes it. It is
// not part of an activity: it never changes a device of the room.
type Control struct {
	ID     string `yaml:"id"`
	Label  string `yaml:"label"`
	Entity string `yaml:"entity,omitempty"`
	// Entities are more entities of the same domain, worked together.
	Entities []string `yaml:"entities,omitempty"`
	// Icon is one of Icons. Empty is bulb for a light or a switch and
	// blinds for a cover.
	Icon string `yaml:"icon,omitempty"`
}

// All is the entity and the entities of the control.
func (x Control) All() []string {
	var all []string
	if x.Entity != "" {
		all = append(all, x.Entity)
	}
	return append(all, x.Entities...)
}

// Domain is the Home Assistant domain of the control, such as cover.
func (x Control) Domain() string {
	all := x.All()
	if len(all) == 0 {
		return ""
	}
	d, _, _ := strings.Cut(all[0], ".")
	return d
}

// ControlDomains are the Home Assistant domains of a control.
var ControlDomains = []string{"light", "switch", "cover"}

// App is an app tile: a tap opens the app on its device.
type App struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
	// Launch is what opens the app: a deep link that the app declares,
	// such as vnd.youtube.launch://, or an Android package name, such as
	// com.google.android.youtube.tv. A package name opens through the Play
	// Store (market://launch?id=), which a change of the Play Store broke
	// for many apps: use a deep link when the app has one.
	Launch string `yaml:"launch"`
	// Package is the Android package name of the app, such as
	// com.google.android.youtube.tv. The device reports it for the app on
	// the screen, and the room shows the label of the tile for it. Empty is
	// Launch.
	Package string `yaml:"package,omitempty"`
	// Color is the color of the tile, such as "#1ba1e2". Empty is the
	// accent color.
	Color string `yaml:"color,omitempty"`
	// Icon is a white glyph in the middle of the tile, one of Icons: the
	// icon of an app, such as youtube, or a generic outline. Empty shows
	// the initial of the label.
	Icon string `yaml:"icon,omitempty"`
}

// Icons are the names of the glyphs of the app tiles. The web app draws
// them (ICON_APPS in app.js).
var Icons = []string{
	// Traces of the icons of apps.
	"youtube", "crunchyroll", "tailscale", "moonfin", "movie-night",
	// Generic outline glyphs.
	"moon", "play", "film", "network", "tv", "music", "globe", "star", "game", "book", "bulb", "blinds",
}

// Activity is a target state of the room ([[activities]]).
type Activity struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
	// Hint is the grey line below the label, such as "jellyfin · youtube".
	Hint string `yaml:"hint,omitempty"`
	// Kind is watch or listen. It chooses the page where the app opens.
	Kind string `yaml:"kind"`
	// Pad, Volume and Now are the devices of the pad, of the volume
	// buttons, and of what plays now.
	Pad    string `yaml:"pad,omitempty"`
	Volume string `yaml:"volume,omitempty"`
	Now    string `yaml:"now,omitempty"`
	Scene  string `yaml:"scene,omitempty"`
	// Target is the state of each device, by device id.
	Target map[string]Target `yaml:"target"`
	// OnPlay is the state of devices when the Now device starts to play
	// while the activity is active, such as the Shield off when music
	// starts. Choosing the activity does not apply it.
	OnPlay map[string]Target `yaml:"on_play,omitempty"`
}

// Target is the target state of one device in an activity.
type Target struct {
	// Power is on or off. Empty leaves the power as it is.
	Power string `yaml:"power,omitempty"`
	Input string `yaml:"input,omitempty"`
	// Wait is a time to wait for the device to reach the power state by
	// itself (for example, a projector that turns on by CEC), before the
	// server sends a command.
	Wait Duration `yaml:"wait,omitempty"`
	// After lists devices that must reach their targets first.
	After []string `yaml:"after,omitempty"`
}

// Duration is a time.Duration written as "15s" in YAML.
type Duration time.Duration

// UnmarshalYAML reads a duration such as "15s".
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*d = Duration(v)
	return nil
}

// D returns the time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

// OffID is the id of the built-in activity that turns the room off.
const OffID = "off"

// Load reads and checks the setup file at path.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse reads and checks a setup file.
func Parse(b []byte) (*Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := c.check(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) check() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("config: "+format, a...)) }
	if c.Room.ID == "" {
		bad("room.id is empty")
	}
	if c.Room.Label == "" {
		c.Room.Label = c.Room.ID
	}
	if len(c.Devices) == 0 {
		bad("no devices")
	}
	needHass, allFake := false, true
	for id, d := range c.Devices {
		allFake = allFake && d.Adapter == "fake"
		if d.NowPlayer != "" {
			needHass = true
		}
		switch d.Adapter {
		case "hass":
			needHass = true
			if d.MediaPlayer == "" && d.Remote == "" {
				bad("device %s: hass needs media_player or remote", id)
			}
		case "atvremote", "roon", "ambeo":
			if d.Address == "" {
				bad("device %s: %s needs address", id, d.Adapter)
			}
			if d.Adapter == "roon" && d.Zone == "" {
				bad("device %s: roon needs zone", id)
			}
		case "fake":
		default:
			bad("device %s: unknown adapter %q", id, d.Adapter)
		}
		seen := map[string]bool{}
		for i, a := range d.Apps {
			if a.ID == "" || a.Launch == "" {
				bad("device %s: app %d needs id and launch", id, i+1)
			}
			if seen[a.ID] {
				bad("device %s: two apps with id %q", id, a.ID)
			}
			seen[a.ID] = true
			if a.Icon != "" && !slices.Contains(Icons, a.Icon) {
				bad("device %s: app %s: icon must be one of %s", id, a.ID, strings.Join(Icons, ", "))
			}
			if a.Color != "" && !isColor(a.Color) {
				bad("device %s: app %s: color must be #rrggbb", id, a.ID)
			}
			if a.Label == "" {
				d.Apps[i].Label = a.ID
			}
		}
		if d.Label == "" {
			d.Label = id
			c.Devices[id] = d
		}
	}
	// Scenes are in Home Assistant, except in a room of fake devices.
	if (len(c.Scenes) > 0 || len(c.Controls) > 0) && !allFake {
		needHass = true
	}
	if c.YouTube != nil && c.YouTube.KeyEnv == "" {
		bad("youtube needs key_env")
	}
	if j := c.Jellyfin; j != nil {
		if j.URL == "" || j.KeyEnv == "" || j.Device == "" {
			bad("jellyfin needs url, key_env and device")
		} else if _, ok := c.Devices[j.Device]; !ok {
			bad("jellyfin: no device %q", j.Device)
		}
	}
	acts := map[string]bool{}
	for _, a := range c.Activities {
		acts[a.ID] = true
	}
	seenSrc := map[string]bool{}
	for i, sr := range c.Search {
		if !slices.Contains(SearchSources, sr.Source) {
			bad("search %d: source must be one of %s", i+1, strings.Join(SearchSources, ", "))
			continue
		}
		if sr.ID == "" {
			c.Search[i].ID = sr.Source
		}
		if sr.Label == "" {
			c.Search[i].Label = c.Search[i].ID
		}
		if seenSrc[c.Search[i].ID] {
			bad("two search sources with id %q", c.Search[i].ID)
		}
		seenSrc[c.Search[i].ID] = true
		d, ok := c.Devices[sr.Device]
		if !ok {
			bad("search %s: no device %q", c.Search[i].ID, sr.Device)
		}
		if sr.App != "" && !slices.ContainsFunc(d.Apps, func(a App) bool { return a.ID == sr.App }) {
			bad("search %s: device %s has no app %q", c.Search[i].ID, sr.Device, sr.App)
		}
		if sr.Activity != "" && !acts[sr.Activity] {
			bad("search %s: no activity %q", c.Search[i].ID, sr.Activity)
		}
		if sr.Source == "jellyfin" && c.Jellyfin == nil {
			bad("search %s: needs jellyfin", c.Search[i].ID)
		}
		if sr.Source == "youtube" && c.YouTube == nil {
			bad("search %s: needs youtube", c.Search[i].ID)
		}
	}
	if needHass && (c.Hass == nil || c.Hass.URL == "") {
		bad("hass.url is needed by a device, a scene or a control")
	}
	ctl := map[string]bool{}
	for i, x := range c.Controls {
		if x.ID == "" || len(x.All()) == 0 {
			bad("control %d needs id and entity or entities", i+1)
		}
		for _, e := range x.All() {
			if d, _, _ := strings.Cut(e, "."); d != x.Domain() {
				bad("control %s: all entities must be of one domain", x.ID)
			}
		}
		if ctl[x.ID] {
			bad("two controls with id %q", x.ID)
		}
		ctl[x.ID] = true
		domain := x.Domain()
		if !slices.Contains(ControlDomains, domain) {
			bad("control %s: entity must be a %s", x.ID, strings.Join(ControlDomains, ", a "))
		}
		if x.Icon == "" {
			c.Controls[i].Icon = "bulb"
			if domain == "cover" {
				c.Controls[i].Icon = "blinds"
			}
		} else if !slices.Contains(Icons, x.Icon) {
			bad("control %s: icon must be one of %s", x.ID, strings.Join(Icons, ", "))
		}
		if x.Label == "" {
			c.Controls[i].Label = x.ID
		}
	}
	seen := map[string]bool{OffID: true}
	for _, a := range c.Activities {
		if a.ID == "" || seen[a.ID] {
			bad("activity %q: empty or used twice (%q is built in)", a.ID, OffID)
		}
		seen[a.ID] = true
		if a.Kind != "watch" && a.Kind != "listen" {
			bad("activity %s: kind must be watch or listen", a.ID)
		}
		for _, ref := range []string{a.Pad, a.Volume, a.Now} {
			if ref != "" && !c.hasDevice(ref) {
				bad("activity %s: no device %q", a.ID, ref)
			}
		}
		if a.Scene != "" && !c.hasScene(a.Scene) {
			bad("activity %s: no scene %q", a.ID, a.Scene)
		}
		for id, t := range a.Target {
			if !c.hasDevice(id) {
				bad("activity %s: no device %q", a.ID, id)
			}
			if t.Power != "" && t.Power != "on" && t.Power != "off" {
				bad("activity %s: device %s: power must be on or off", a.ID, id)
			}
			if t.Input != "" {
				if ins := c.Devices[id].Inputs; c.Devices[id].Adapter != "fake" && ins[t.Input] == "" {
					bad("activity %s: device %s has no input %q", a.ID, id, t.Input)
				}
			}
			for _, dep := range t.After {
				if _, ok := a.Target[dep]; !ok {
					bad("activity %s: device %s: after %q, which has no target", a.ID, id, dep)
				}
			}
		}
		for id, t := range a.OnPlay {
			if !c.hasDevice(id) {
				bad("activity %s: on_play: no device %q", a.ID, id)
			}
			if t.Power != "" && t.Power != "on" && t.Power != "off" {
				bad("activity %s: on_play: device %s: power must be on or off", a.ID, id)
			}
			if len(t.After) > 0 {
				bad("activity %s: on_play: device %s: after is not allowed", a.ID, id)
			}
		}
		if len(a.OnPlay) > 0 && a.Now == "" {
			bad("activity %s: on_play needs a now device", a.ID)
		}
		if hasCycle(a.Target) {
			bad("activity %s: the after lists make a cycle", a.ID)
		}
	}
	return errors.Join(errs...)
}

func (c *Config) hasDevice(id string) bool { _, ok := c.Devices[id]; return ok }

// isColor tells that s is #rrggbb.
func isColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

func (c *Config) hasScene(id string) bool {
	for _, s := range c.Scenes {
		if s.ID == id {
			return true
		}
	}
	return false
}

func hasCycle(t map[string]Target) bool {
	const (
		unseen = iota
		open
		done
	)
	mark := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		switch mark[id] {
		case open:
			return true
		case done:
			return false
		}
		mark[id] = open
		for _, d := range t[id].After {
			if visit(d) {
				return true
			}
		}
		mark[id] = done
		return false
	}
	for id := range t {
		if visit(id) {
			return true
		}
	}
	return false
}

// Activity returns the activity with id, or nil.
func (c *Config) Activity(id string) *Activity {
	for i := range c.Activities {
		if c.Activities[i].ID == id {
			return &c.Activities[i]
		}
	}
	return nil
}

// OffActivity is the built-in activity that turns off every device that
// some activity turns on.
func (c *Config) OffActivity() *Activity {
	a := &Activity{ID: OffID, Label: "off", Target: map[string]Target{}}
	for _, act := range c.Activities {
		for id, t := range act.Target {
			if t.Power == "on" {
				a.Target[id] = Target{Power: "off"}
			}
		}
	}
	return a
}
