package room

import "github.com/runewake2/armrest/internal/device"

// State is the whole state of the room that the phone shows. The server
// sends all of it after each change ([[protocol]]).
type State struct {
	Room   string `json:"room"`
	Label  string `json:"label"`
	Accent string `json:"accent,omitempty"`
	// Activity is the id of the active activity, "off", or empty when
	// the server does not know.
	Activity   string     `json:"activity"`
	Kind       string     `json:"kind,omitempty"`
	Activities []Activity `json:"activities"`
	// Running tells that the reconciler works on the activity.
	Running  bool   `json:"running"`
	Progress []Step `json:"progress,omitempty"`
	// Match tells that the observed state of the room matches the active
	// activity. When false, the phone offers "fix".
	Match    bool        `json:"match"`
	Devices  []DevInfo   `json:"devices"`
	Pad      *PadInfo    `json:"pad,omitempty"`
	Volume   *VolumeInfo `json:"volume,omitempty"`
	Now      *NowInfo    `json:"now,omitempty"`
	Queue    *QueueInfo  `json:"queue,omitempty"`
	Scenes   []Scene     `json:"scenes,omitempty"`
	Apps     []App       `json:"apps,omitempty"`
	Controls []Control   `json:"controls,omitempty"`
}

// Activity is one entry of the watch page.
type Activity struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
	Kind  string `json:"kind"`
	// Pad: the activity has a device for the pad, so the pad page shows.
	Pad bool `json:"pad,omitempty"`
}

// Step statuses.
const (
	StepWait = "wait" // the server works on it
	StepDone = "done" // observed at the target
	StepSent = "sent" // sent, but the device does not report its state
	StepFail = "fail"
)

// Step is the progress of one device in an activity.
type Step struct {
	Device string `json:"device"`
	Label  string `json:"label"`
	Status string `json:"status"`
	// Detail is a short text, such as "warming up" or the error.
	Detail string `json:"detail,omitempty"`
}

// DevInfo is one device with its state.
type DevInfo struct {
	ID    string       `json:"id"`
	Label string       `json:"label"`
	State device.State `json:"state"`
}

// PadInfo is the device of the pad page.
type PadInfo struct {
	Device string `json:"device"`
	Label  string `json:"label"`
	Text   bool   `json:"text"`
	Online bool   `json:"online"`
	// Field tells that a text field on the device has the focus, and Asks
	// counts the times the device asked for text (device.State.TextAsks).
	Field bool `json:"field,omitempty"`
	Asks  int  `json:"asks,omitempty"`
}

// VolumeInfo is the volume of the volume device.
type VolumeInfo struct {
	Device   string `json:"device"`
	Label    string `json:"label"`
	Level    int    `json:"level"`
	Muted    bool   `json:"muted"`
	Observed bool   `json:"observed"`
	// Settable tells that the device sets a level (vol "set"), not only
	// steps.
	Settable bool `json:"settable,omitempty"`
	// Max is the highest level: 100, or less (the AMBEO shows 0 to 50).
	Max int `json:"max"`
}

// NowInfo is what plays now on the now-playing device.
type NowInfo struct {
	Device string `json:"device"`
	Label  string `json:"label"`
	App    string `json:"app,omitempty"`
	device.NowPlaying
}

// QueueInfo is the queue of the now-playing device, such as a Roon zone.
// The first item plays now.
type QueueInfo struct {
	Device string             `json:"device"`
	Items  []device.QueueItem `json:"items"`
}

// Scene is one tile of the room page.
type Scene struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Control is a tile of a light, a switch or a cover. State is observed:
// on, off, open, closed, opening or closing, or empty when not known.
type Control struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // light, switch or cover
	Icon  string `json:"icon"`
	State string `json:"state,omitempty"`
}

// App is an app tile of a device.
type App struct {
	Device string `json:"device"`
	ID     string `json:"id"`
	Label  string `json:"label"`
	Color  string `json:"color,omitempty"`
	Icon   string `json:"icon,omitempty"`
}
