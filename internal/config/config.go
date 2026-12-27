// Package config reads and checks the setup file of Armrest.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the whole setup file.
type Config struct {
	Room       Room              `yaml:"room"`
	Hass       *Hass             `yaml:"hass,omitempty"`
	Devices    map[string]Device `yaml:"devices"`
	Scenes     []Scene           `yaml:"scenes,omitempty"`
	Activities []Activity        `yaml:"activities"`
	// Accent is the accent color of the UI, such as "#ff0097".
	Accent string `yaml:"accent,omitempty"`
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
	// position that the Android TV Remote entity does not have.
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

// App is an app tile: a tap opens the app on its device.
type App struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
	// Launch is an Android package name, such as
	// com.google.android.youtube.tv, or a link that the device opens.
	Launch string `yaml:"launch"`
	// Color is the color of the tile, such as "#1ba1e2". Empty is the
	// accent color.
	Color string `yaml:"color,omitempty"`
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
	if len(c.Scenes) > 0 && !allFake {
		needHass = true
	}
	if needHass && (c.Hass == nil || c.Hass.URL == "") {
		bad("hass.url is needed by a device or a scene")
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
