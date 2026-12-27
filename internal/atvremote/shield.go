// Package atvremote is the direct adapter for an NVIDIA Shield (or another
// Android TV or Google TV device). It speaks the Android TV Remote protocol
// v2: the protocol of the Google TV phone app, and of the Python library
// androidtvremote2 that Home Assistant uses.
//
// The protocol has two parts. Pair runs once, on port 6467: the device
// shows a code, and the device then trusts the client certificate. A
// Shield keeps a TLS connection open on port 6466 and sends keys, text,
// and power on it. The device sends its power state, the current app, and
// the volume. All messages are protobuf messages with a varint length
// prefix. The package has its own small protobuf encoder (wire.go).
package atvremote

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/runewake2/armrest/internal/device"
)

// Interfaces that Shield implements.
var (
	_ device.Device  = (*Shield)(nil)
	_ device.Holder  = (*Shield)(nil)
	_ device.Texter  = (*Shield)(nil)
	_ device.Powerer = (*Shield)(nil)
)

// ErrNotConnected tells that the Shield has no ready connection. The
// package never queues a command for later.
var ErrNotConnected = errors.New("atvremote: not connected")

// Timing of the connection.
const (
	backoffMin = 100 * time.Millisecond
	backoffMax = 5 * time.Second
	// idleTimeout closes a connection that gets no message for this time.
	// The device sends a ping each 5 s, so a silent connection is dead.
	// androidtvremote2 uses the same value.
	idleTimeout = 16 * time.Second
	// writeTimeout is the longest time for one write.
	writeTimeout = 2 * time.Second
)

// features are the features that the Shield asks for. They are the
// features of androidtvremote2 with IME on and voice off.
const features = featurePing | featureKey | featureIME | featurePower | featureVolume | featureAppLink

// Shield is the adapter for one device.
type Shield struct {
	id       string
	addr     string
	stateDir string
	logf     func(string, ...any)

	writeMu sync.Mutex // one writer on conn at a time

	mu    sync.Mutex
	conn  *tls.Conn // nil when not ready
	state device.State
	// IME counters, as remote.py of androidtvremote2 keeps them.
	imeCounter      int32
	fieldCounter    int32
	hasImeCounter   bool
	hasFieldCounter bool
}

// New returns a Shield for the device at addr. If addr has no port, the
// Shield uses port 6466. stateDir must have the client certificate that
// Pair made. logf gets the log lines; it can be nil.
func New(id, addr, stateDir string, logf func(string, ...any)) *Shield {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Shield{id: id, addr: withPort(addr, RemotePort), stateDir: stateDir, logf: logf}
}

// ID returns the id of the device in the setup file.
func (s *Shield) ID() string { return s.id }

// State returns the last known state. It does not block on the network.
func (s *Shield) State() device.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.state
	if st.Volume != nil {
		v := *st.Volume
		st.Volume = &v
	}
	return st
}

// CanHold returns true: the protocol has separate key down and key up.
func (s *Shield) CanHold() bool { return true }

// Run connects to the device and keeps the connection until ctx ends. When
// the connection fails, Run waits and connects again. The wait starts at
// 100 ms and doubles to 5 s. Run calls changed after each change of the
// state.
func (s *Shield) Run(ctx context.Context, changed func()) {
	if changed == nil {
		changed = func() {}
	}
	wait := backoffMin
	for ctx.Err() == nil {
		ready, err := s.session(ctx, changed)
		if ctx.Err() != nil {
			return
		}
		if ready {
			wait = backoffMin
		}
		s.logf("atvremote %s: connection to %s ended: %v; retry in %v", s.id, s.addr, err, wait)
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		wait = min(2*wait, backoffMax)
	}
}

// session runs one connection. It returns true if the connection got
// ready.
func (s *Shield) session(ctx context.Context, changed func()) (ready bool, err error) {
	cert, err := loadCert(s.stateDir)
	if err != nil {
		return false, fmt.Errorf("client certificate (pair first): %w", err)
	}
	conn, err := dialTLS(ctx, s.addr, cert)
	if err != nil {
		return false, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()
	defer func() {
		s.mu.Lock()
		was := s.state.Online
		s.conn = nil
		s.state.Online = false
		s.mu.Unlock()
		if was {
			changed()
		}
	}()

	r := bufio.NewReader(conn)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		b, err := readFrame(r)
		if err != nil {
			return ready, err
		}
		var m remoteMessage
		if err := m.unmarshal(b); err != nil {
			// androidtvremote2 also skips a message that it cannot parse.
			s.logf("atvremote %s: bad message: %v", s.id, err)
			continue
		}
		reply, isChange, nowReady := s.handle(conn, &m)
		if reply != nil {
			if err := s.write(conn, reply); err != nil {
				return ready, err
			}
		}
		if nowReady {
			ready = true
		}
		if isChange {
			changed()
		}
	}
}

// handle updates the state from one message of the device. It returns the
// reply, if any, whether the state changed, and whether the connection got
// ready by this message.
func (s *Shield) handle(conn *tls.Conn, m *remoteMessage) (reply *remoteMessage, isChange, nowReady bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.state
	switch {
	case m.Configure != nil:
		active := int32(features) & m.Configure.Code1
		if active&featureKey == 0 {
			s.logf("atvremote %s: device does not support keys (features %#x)", s.id, m.Configure.Code1)
		}
		if di := m.Configure.DeviceInfo; di != nil {
			s.logf("atvremote %s: device %s %s, app %s", s.id, di.Vendor, di.Model, di.AppVersion)
		}
		// The same answer as androidtvremote2.
		reply = &remoteMessage{Configure: &remoteConfigure{
			Code1: active,
			DeviceInfo: &remoteDeviceInfo{
				Unknown1:    1,
				Unknown2:    "1",
				PackageName: "atvremote",
				AppVersion:  "1.0.0",
			},
		}}
	case m.SetActive != nil:
		reply = &remoteMessage{SetActive: &remoteSetActive{Active: features}}
	case m.PingRequest != nil:
		reply = &remoteMessage{PingResponse: &remotePingResponse{Val1: m.PingRequest.Val1}}
	case m.Start != nil:
		// The device is ready for commands. Started tells the power state.
		if s.conn == nil {
			s.conn = conn
			nowReady = true
		}
		p := device.PowerOff
		if m.Start.Started {
			p = device.PowerOn
		}
		isChange = !st.Online || !st.Observed || st.Power != p
		st.Online, st.Observed, st.Power = true, true, p
	case m.ImeKeyInject != nil:
		k := m.ImeKeyInject
		app := ""
		s.imeCounter, s.fieldCounter = 0, 0
		if k.AppInfo != nil {
			app = k.AppInfo.AppPackage
			s.imeCounter = k.AppInfo.Counter
		}
		if k.TextFieldStatus != nil {
			s.fieldCounter = k.TextFieldStatus.CounterField
		}
		s.hasImeCounter = s.imeCounter != 0
		s.hasFieldCounter = s.fieldCounter != 0
		if app != st.App {
			// A new app has no focused text field until the device
			// says so. Unverified on a real device.
			st.App = app
			st.TextField = false
			isChange = true
		}
	case m.ImeShowRequest != nil:
		if tf := m.ImeShowRequest.TextFieldStatus; tf != nil {
			s.fieldCounter = tf.CounterField
			s.hasFieldCounter = true
		}
		// The device shows its keyboard: a text field has the focus.
		st.TextField = true
		st.TextAsks++
		isChange = true
	case m.ImeBatchEdit != nil:
		if !s.hasImeCounter {
			s.imeCounter = m.ImeBatchEdit.ImeCounter
		}
		if !s.hasFieldCounter {
			s.fieldCounter = m.ImeBatchEdit.FieldCounter
		}
	case m.SetVolumeLevel != nil:
		v := m.SetVolumeLevel
		level := 0
		if v.VolumeMax > 0 {
			level = int((uint64(v.VolumeLevel)*100 + uint64(v.VolumeMax)/2) / uint64(v.VolumeMax))
		}
		nv := device.Volume{Level: level, Muted: v.VolumeMuted}
		if st.Volume == nil || *st.Volume != nv {
			st.Volume = &nv
			isChange = true
		}
	case m.Error != nil:
		s.logf("atvremote %s: device reported an error (value %v)", s.id, m.Error.Value)
	}
	return reply, isChange, nowReady
}

// write sends one message in one Write call.
func (s *Shield) write(conn *tls.Conn, m *remoteMessage) error {
	b := frame(m.marshal())
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err := conn.Write(b)
	return err
}

// send sends m on the ready connection. It returns ErrNotConnected at once
// if there is none.
func (s *Shield) send(ctx context.Context, m *remoteMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()
	if conn == nil {
		return ErrNotConnected
	}
	if err := s.write(conn, m); err != nil {
		// Close the connection, so that Run connects again.
		conn.Close()
		return fmt.Errorf("atvremote: send: %w", err)
	}
	return nil
}

// commonKeys maps the common keys of the room to Android key codes.
var commonKeys = map[device.Key]string{
	device.KeyUp:        "KEYCODE_DPAD_UP",
	device.KeyDown:      "KEYCODE_DPAD_DOWN",
	device.KeyLeft:      "KEYCODE_DPAD_LEFT",
	device.KeyRight:     "KEYCODE_DPAD_RIGHT",
	device.KeySelect:    "KEYCODE_DPAD_CENTER",
	device.KeyBack:      "KEYCODE_BACK",
	device.KeyHome:      "KEYCODE_HOME",
	device.KeyMenu:      "KEYCODE_MENU",
	device.KeyPlayPause: "KEYCODE_MEDIA_PLAY_PAUSE",
}

// keyCode returns the Android key code of k. k is a common key, or the
// name of an Android key code, such as KEYCODE_VOLUME_UP or volume_up.
func keyCode(k device.Key) (int32, error) {
	name, ok := commonKeys[k]
	if !ok {
		name = strings.ToUpper(strings.ReplaceAll(string(k), "-", "_"))
		if !strings.HasPrefix(name, "KEYCODE_") {
			name = "KEYCODE_" + name
		}
	}
	code, ok := keyCodes[name]
	if !ok {
		return 0, fmt.Errorf("atvremote: unknown key %q", k)
	}
	return code, nil
}

// direction returns the RemoteDirection of p.
func direction(p device.Press) (int32, error) {
	switch p {
	case device.Tap, "":
		return directionShort, nil
	case device.Down:
		return directionStartLong, nil
	case device.Up:
		return directionEndLong, nil
	}
	return 0, fmt.Errorf("atvremote: unknown press %q", p)
}

// Key sends key k. Tap sends a short press. Down starts a long press, and
// Up ends it. Key returns ErrNotConnected at once if the Shield is not
// connected.
func (s *Shield) Key(ctx context.Context, k device.Key, p device.Press) error {
	code, err := keyCode(k)
	if err != nil {
		return err
	}
	dir, err := direction(p)
	if err != nil {
		return err
	}
	return s.send(ctx, &remoteMessage{KeyInject: &remoteKeyInject{KeyCode: code, Direction: dir}})
}

// SetText makes the text of the focused text field equal to text. It
// sends one IME batch edit with the counters that the device sent last.
// The cursor goes to the end of the text.
// Launch opens an app or a link. A package name opens as
// market://launch?id=<package>, as androidtvremote2 does it.
func (s *Shield) Launch(ctx context.Context, target string) error {
	link := target
	if !strings.Contains(target, "://") {
		link = "market://launch?id=" + target
	}
	return s.send(ctx, &remoteMessage{AppLinkLaunch: &remoteAppLinkLaunch{AppLink: link}})
}

// EditText deletes del characters with KEYCODE_DEL, then inserts insert at
// the cursor. The device inserts each text of an IME batch edit, so a new
// letter must go alone: the whole text again would type it twice.
func (s *Shield) EditText(ctx context.Context, del int, insert string) error {
	for range min(del, 200) {
		if err := s.Key(ctx, "KEYCODE_DEL", device.Tap); err != nil {
			return err
		}
	}
	if insert == "" {
		return nil
	}
	return s.SetText(ctx, insert)
}

// SetText inserts text at the cursor (an IME batch edit).
func (s *Shield) SetText(ctx context.Context, text string) error {
	s.mu.Lock()
	imeCounter, fieldCounter := s.imeCounter, s.fieldCounter
	s.mu.Unlock()
	return s.send(ctx, textMessage(imeCounter, fieldCounter, text))
}

// textMessage returns the IME batch edit that sets the field to text. The
// cursor position counts UTF-16 units, as Android does.
func textMessage(imeCounter, fieldCounter int32, text string) *remoteMessage {
	n := int32(len(utf16.Encode([]rune(text))))
	return &remoteMessage{ImeBatchEdit: &remoteImeBatchEdit{
		ImeCounter:   imeCounter,
		FieldCounter: fieldCounter,
		EditInfo: []remoteEditInfo{{
			Insert:          1,
			TextFieldStatus: &remoteImeObject{Start: n, End: n, Value: text},
		}},
	}}
}

// SetPower turns the device on or off. It sends KEYCODE_WAKEUP or
// KEYCODE_SLEEP. These keys are not toggles. SetPower sends nothing if the
// device reported that it is already in the wanted state.
func (s *Shield) SetPower(ctx context.Context, on bool) error {
	want := device.PowerOff
	key := device.Key("KEYCODE_SLEEP")
	if on {
		want, key = device.PowerOn, "KEYCODE_WAKEUP"
	}
	s.mu.Lock()
	connected := s.conn != nil
	same := s.state.Observed && s.state.Power == want
	s.mu.Unlock()
	if !connected {
		return ErrNotConnected
	}
	if same {
		return nil
	}
	return s.Key(ctx, key, device.Tap)
}
