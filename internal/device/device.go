// Package device defines the interface between the room and the adapters
// of the devices. Each device in the room is one Device. A device does only
// the commands of the interfaces that it implements, such as Keyer or
// Volumer. The room checks for them with a type assertion.
package device

import (
	"context"
	"time"
)

// Power is the power state of a device.
type Power string

const (
	PowerUnknown Power = ""
	PowerOn      Power = "on"
	PowerOff     Power = "off"
	// PowerWarming is a device that turns on, such as a projector that
	// warms up. The room treats it as on, but not ready.
	PowerWarming Power = "warming"
	// PowerCooling is a device that turns off.
	PowerCooling Power = "cooling"
)

// State is the last state of a device.
type State struct {
	// Online tells that the adapter is connected to the device.
	Online bool `json:"online"`
	// Observed tells that the device reported the state. False means
	// that the adapter only knows what it sent (assumed state).
	Observed bool   `json:"observed"`
	Power    Power  `json:"power,omitempty"`
	Input    string `json:"input,omitempty"`
	// App is the app or game on the screen, if the device reports it.
	App    string      `json:"app,omitempty"`
	Volume *Volume     `json:"volume,omitempty"`
	Now    *NowPlaying `json:"now,omitempty"`
	// Text tells that a text field has the focus on the device, so the
	// phone can open its keyboard.
	TextField bool `json:"textField,omitempty"`
	// TextAsks counts the times the device showed its keyboard: each new
	// text field adds one, so the phone can open its keyboard each time.
	TextAsks int `json:"textAsks,omitempty"`
}

// Volume is the volume of a device, 0 to 100.
type Volume struct {
	Level int  `json:"level"`
	Muted bool `json:"muted"`
	// Max is the highest level, such as 50 on a display that shows half;
	// zero is 100.
	Max int `json:"max,omitempty"`
}

// NowPlaying is what a device plays.
type NowPlaying struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	// Artist and Album are of a track, when the device tells them apart,
	// for the lyrics.
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
	// Art is a URL of the image, or empty.
	Art string `json:"art,omitempty"`
	// Playing is false when paused.
	Playing bool `json:"playing"`
	// Position and Duration are in seconds. Position is the position at
	// Since. Duration is zero for a stream.
	Position float64   `json:"position"`
	Duration float64   `json:"duration"`
	Since    time.Time `json:"since"`
}

// Device is one device of the room.
type Device interface {
	// ID is the id of the device in the setup file.
	ID() string
	// State is the last known state. It never blocks.
	State() State
	// Run connects to the device and keeps the connection until ctx ends.
	// It calls changed after each change of the state. Run reconnects by
	// itself, and it returns only when ctx ends.
	Run(ctx context.Context, changed func())
}

// Key is a key name of the remote: up, down, left, right, select, back,
// home, menu, play-pause, and others that a device supports.
type Key string

// Common keys. An adapter maps them to the names of its device.
const (
	KeyUp        Key = "up"
	KeyDown      Key = "down"
	KeyLeft      Key = "left"
	KeyRight     Key = "right"
	KeySelect    Key = "select"
	KeyBack      Key = "back"
	KeyHome      Key = "home"
	KeyMenu      Key = "menu"
	KeyPlayPause Key = "play-pause"
	// KeyCaptions turns subtitles on or off, in the apps that know it.
	KeyCaptions Key = "captions"
	// KeyEnter is the enter key: it sends the text of a search field.
	KeyEnter Key = "enter"
)

// Press is how a key is pressed.
type Press string

const (
	// Tap is a short press: down and up.
	Tap Press = "tap"
	// Down starts a hold.
	Down Press = "down"
	// Up ends a hold.
	Up Press = "up"
)

// Keyer sends keys.
type Keyer interface {
	Key(ctx context.Context, k Key, p Press) error
}

// Holder is a Keyer that supports Down and Up. A Keyer that is not a
// Holder gets repeated taps from the room while a key is held.
type Holder interface {
	Keyer
	CanHold() bool
}

// Texter types text into the text field that has the focus on the device.
type Texter interface {
	// SetText makes the text of the field equal to text.
	SetText(ctx context.Context, text string) error
}

// TextEditor is a Texter that edits the field at its cursor: it deletes
// del characters before the cursor, then inserts insert. A device that
// inserts each text it gets (the Android TV Remote protocol) must get only
// the change, not the whole text again.
type TextEditor interface {
	EditText(ctx context.Context, del int, insert string) error
}

// Powerer turns a device on and off.
type Powerer interface {
	SetPower(ctx context.Context, on bool) error
}

// Inputer selects an input, by its id in the setup file.
type Inputer interface {
	SetInput(ctx context.Context, input string) error
}

// Volumer changes the volume.
type Volumer interface {
	// VolumeStep changes the volume by one step up or down.
	VolumeStep(ctx context.Context, up bool) error
	SetMute(ctx context.Context, muted bool) error
}

// VolumeSetter is a Volumer that sets a level, 0 to 100, at once. A set
// of the level is better than steps: the last level wins, and steps that
// wait do not move the volume after the press ends.
type VolumeSetter interface {
	SetVolume(ctx context.Context, level int) error
}

// Media is a transport action.
type Media string

const (
	MediaPlayPause Media = "play-pause"
	MediaNext      Media = "next"
	MediaPrevious  Media = "previous"
)

// Mediaer controls playback.
type Mediaer interface {
	Media(ctx context.Context, a Media) error
}

// Launcher opens an app on the device.
type Launcher interface {
	// Launch opens target: an Android package name, such as
	// com.google.android.youtube.tv, or a link, such as https://...
	Launch(ctx context.Context, target string) error
}

// QueueItem is one track of the queue of a player.
type QueueItem struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle,omitempty"`
	Art      string  `json:"art,omitempty"`
	Length   float64 `json:"length,omitempty"`
}

// Queuer is a player with a queue, such as a Roon zone. The first item is
// the track that plays now.
type Queuer interface {
	// Queue is the queue that the device last reported. It never blocks.
	Queue() []QueueItem
	// PlayFrom plays the queue from the item with the id.
	PlayFrom(ctx context.Context, id string) error
}

// Seeker moves the position of what plays now.
type Seeker interface {
	// Seek moves to the position in seconds from the start.
	Seek(ctx context.Context, seconds float64) error
}

// Scener turns on a scene of the room, such as lights for a film.
type Scener interface {
	Scene(ctx context.Context, id string) error
}

// Switcher works the controls of the room, such as lights and blinds,
// outside the activities.
type Switcher interface {
	// Switch does an action: on, off, open, close or stop.
	Switch(ctx context.Context, entity, action string) error
	// Status is the observed state of the entity: on, off, open, closed,
	// opening or closing. Empty is not known.
	Status(entity string) string
	// Watch calls f after each change of the entity.
	Watch(entity string, f func())
}
