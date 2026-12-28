package roon

// The fake Core and the tests of the registration are ported from the tests
// of the Roon search provider of TailDash (cmd/search-roon/roon_test.go,
// MIT license, same author).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/runewake2/armrest/internal/device"
)

const (
	fakeToken = "token-of-the-fake-core"
	fakeJPEG  = "\xff\xd8\xff\xe0\x00\x10JFIF\x00fake image"
)

// fakeCore is a small Roon Core: the registry, the transport and the image
// services, over MOO on a WebSocket, as node-roon-api and its services
// describe them.
type fakeCore struct {
	levels []string // the browse levels of search
	t      *testing.T
	mu     sync.Mutex

	approved   bool     // the extension is enabled in Roon
	registers  []string // the token of each register request
	pendingReg func()   // answers the open register request
	zones      []map[string]any
	// subs send an answer to each open subscribe_zones.
	subs       []func(verb, name string, body any)
	subscribes int
	requests   []string // "<name> <body>" of control, change_volume and mute
	images     []string
	pingOK     chan bool
	conns      []*websocket.Conn
}

func kitchen() map[string]any {
	return map[string]any{
		"zone_id": "1601bb42", "display_name": "Kitchen", "state": "playing",
		"now_playing": map[string]any{
			"image_key": "img-kob", "length": 545, "seek_position": 12,
			"one_line":   map[string]any{"line1": "So What - Miles Davis"},
			"two_line":   map[string]any{"line1": "So What", "line2": "Miles Davis"},
			"three_line": map[string]any{"line1": "So What", "line2": "Miles Davis", "line3": "Kind of Blue"},
		},
		"outputs": []any{
			map[string]any{"output_id": "out-fixed", "display_name": "Fixed DAC"},
			map[string]any{"output_id": "out-amp", "display_name": "Amp", "volume": map[string]any{
				"type": "db", "min": -80, "max": 0, "value": -20, "step": 1, "is_muted": false,
			}},
			map[string]any{"output_id": "out-sub", "display_name": "Sub", "volume": map[string]any{
				"type": "number", "min": 0, "max": 100, "value": 50, "step": 1, "is_muted": false,
			}},
		},
	}
}

func newFakeCore(t *testing.T) *fakeCore {
	return &fakeCore{t: t, pingOK: make(chan bool, 4), zones: []map[string]any{
		kitchen(),
		{"zone_id": "1601cc77", "display_name": "Living Room", "state": "stopped", "outputs": []any{}},
	}}
}

func (f *fakeCore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api" {
		http.NotFound(w, r)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	f.mu.Lock()
	f.conns = append(f.conns, ws)
	f.mu.Unlock()
	ws.SetReadLimit(1 << 20)
	ctx := r.Context()
	var wmu sync.Mutex
	write := func(b []byte) {
		wmu.Lock()
		defer wmu.Unlock()
		ws.Write(ctx, websocket.MessageBinary, b)
	}
	send := func(verb, name, id string, body any) {
		b, err := encodeMessage(verb, name, id, body)
		if err != nil {
			f.t.Error(err)
			return
		}
		write(b)
	}
	// The Core pings the extension.
	send(verbRequest, svcPing+"/ping", "900", nil)
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		m, err := parseMessage(b)
		if err != nil {
			f.t.Errorf("fake core: %v: %q", err, b)
			return
		}
		if m.verb != verbRequest {
			if m.requestID == "900" {
				f.pingOK <- m.verb == verbComplete && m.name == "Success"
			}
			continue
		}
		var body map[string]any
		if len(m.body) > 0 {
			if m.contentType != "application/json" {
				f.t.Errorf("fake core: content type %q", m.contentType)
			}
			if err := json.Unmarshal(m.body, &body); err != nil {
				f.t.Errorf("fake core: %v", err)
			}
		}
		f.handle(m, body, send, write)
	}
}

func (f *fakeCore) handle(m *message, body map[string]any, send func(verb, name, id string, body any), write func([]byte)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ok := func(v any) { send(verbComplete, "Success", m.requestID, v) }
	switch m.service + "/" + m.name {
	case svcRegistry + "/info":
		ok(map[string]any{"core_id": "c0re-1d", "display_name": "Fake Core", "display_version": "2.0 (build 1500)"})
	case svcRegistry + "/register":
		tok, _ := body["token"].(string)
		f.registers = append(f.registers, tok)
		for _, k := range []string{"extension_id", "display_name", "display_version", "publisher", "email", "required_services", "optional_services", "provided_services"} {
			if _, ok := body[k]; !ok {
				f.t.Errorf("register: no %s in %v", k, body)
			}
		}
		if body["extension_id"] != ExtensionID || body["display_name"] != DisplayName {
			f.t.Errorf("register: extension %v %v", body["extension_id"], body["display_name"])
		}
		if ps, _ := body["provided_services"].([]any); !slices.Contains(ps, any(svcPing)) {
			f.t.Errorf("register: provided_services %v has no ping", ps)
		}
		reg := func() {
			send(verbContinue, "Registered", m.requestID, map[string]any{
				"core_id": "c0re-1d", "display_name": "Fake Core", "display_version": "2.0 (build 1500)", "token": fakeToken,
				"provided_services": []string{svcTransport, svcImage}, "http_port": 9330,
			})
		}
		if f.approved || tok == fakeToken {
			reg()
		} else {
			f.pendingReg = reg
		}
	case svcTransport + "/subscribe_zones":
		if _, okK := body["subscription_key"].(float64); !okK {
			f.t.Errorf("subscribe_zones: body %v", body)
		}
		f.subscribes++
		id := m.requestID
		f.subs = append(f.subs, func(verb, name string, body any) { send(verb, name, id, body) })
		send(verbContinue, "Subscribed", id, map[string]any{"zones": f.zones})
	case svcTransport + "/control", svcTransport + "/change_volume", svcTransport + "/mute", svcTransport + "/seek":
		keys := make([]string, 0, len(body))
		for k := range body {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var parts []string
		for _, k := range keys {
			parts = append(parts, fmt.Sprint(k, "=", body[k]))
		}
		f.requests = append(f.requests, m.name+" "+strings.Join(parts, " "))
		ok(nil)
	case svcBrowse + "/browse", svcBrowse + "/load":
		f.browseReq(m, body, ok)
	case svcImage + "/get_image":
		key, _ := body["image_key"].(string)
		f.images = append(f.images, fmt.Sprint(key, " ", body["scale"], " ", body["width"], "x", body["height"], " ", body["format"]))
		if key == "img-none" {
			send(verbComplete, "InvalidRequest", m.requestID, nil)
			break
		}
		b := []byte(fakeJPEG)
		hdr := fmt.Sprintf("MOO/1 COMPLETE Success\nRequest-Id: %s\nContent-Length: %d\nContent-Type: image/jpeg\n\n", m.requestID, len(b))
		write(append([]byte(hdr), b...))
	default:
		send(verbComplete, "InvalidRequest", m.requestID, map[string]string{"error": "unknown request " + m.service + "/" + m.name})
	}
}

func (f *fakeCore) approve() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.approved = true
	if f.pendingReg != nil {
		f.pendingReg()
		f.pendingReg = nil
	}
}

// change sends a "Changed" answer to each open subscription.
func (f *fakeCore) change(body map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.subs {
		s(verbContinue, "Changed", body)
	}
}

// drop closes each connection to the fake Core.
func (f *fakeCore) drop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		c.CloseNow()
	}
	f.conns, f.subs = nil, nil
}

func (f *fakeCore) lastRequests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

// startFake starts the fake Core, and returns its address.
func startFake(t *testing.T, f *fakeCore) string {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String()
}

// logs keeps the log lines of a test.
type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logs) count(sub string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, s := range l.lines {
		if strings.Contains(s, sub) {
			n++
		}
	}
	return n
}

// startZone runs a Zone for the zone name on addr, and stops it at the end
// of the test. It returns the Zone and the count of the calls of changed.
func startZone(t *testing.T, addr, name, dir string, l *logs) (*Zone, *atomic.Int64) {
	t.Helper()
	z := New("music", addr, name, dir, l.logf)
	z.waitLog = 50 * time.Millisecond
	z.retry = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var n atomic.Int64
	go func() { z.Run(ctx, func() { n.Add(1) }); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return z, &n
}

// approvedZone starts an approved fake Core and a Zone of Kitchen, and
// waits until the Zone has the zone.
func approvedZone(t *testing.T) (*fakeCore, *Zone, *atomic.Int64) {
	t.Helper()
	f := newFakeCore(t)
	f.approved = true
	z, n := startZone(t, startFake(t, f), "Kitchen", t.TempDir(), &logs{})
	waitFor(t, "the zone", func() bool { return z.State().Observed })
	return f, z, n
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestMessageRoundTrip(t *testing.T) {
	b, err := encodeMessage(verbRequest, svcRegistry+"/register", "3", map[string]string{"a": "b"})
	if err != nil {
		t.Fatal(err)
	}
	want := "MOO/1 REQUEST com.roonlabs.registry:1/register\nRequest-Id: 3\nContent-Length: 9\nContent-Type: application/json\n\n{\"a\":\"b\"}"
	if string(b) != want {
		t.Errorf("encode = %q, want %q", b, want)
	}
	m, err := parseMessage(b)
	if err != nil {
		t.Fatal(err)
	}
	if m.verb != verbRequest || m.service != svcRegistry || m.name != "register" || m.requestID != "3" || string(m.body) != `{"a":"b"}` {
		t.Errorf("parse = %+v", m)
	}
	b, _ = encodeMessage(verbComplete, "Success", "4", nil)
	if string(b) != "MOO/1 COMPLETE Success\nRequest-Id: 4\n\n" {
		t.Errorf("no body = %q", b)
	}
	if m, err := parseMessage(b); err != nil || m.name != "Success" || m.body != nil {
		t.Errorf("parse no body = %+v, %v", m, err)
	}
	for _, bad := range []string{
		"MOO/1 COMPLETE Success\n\n",                                                                     // no Request-Id
		"HTTP/1.1 200 OK\nRequest-Id: 1\n\n",                                                             // not MOO
		"MOO/1 REQUEST noslash\nRequest-Id: 1\n\n",                                                       // no service
		"MOO/1 COMPLETE Success\nRequest-Id: 1\nContent-Type: x\n\n",                                     // type, no length
		"MOO/1 COMPLETE Success\nRequest-Id: 1\nContent-Length: 2\n\n{}",                                 // length, no type
		"MOO/1 COMPLETE Success\nRequest-Id: 1\n\ndata",                                                  // data, no length
		"MOO/1 COMPLETE Success\nRequest-Id: 1\nContent-Length: 9\nContent-Type: application/json\n\n{}", // short
		"MOO/1 COMPLETE Success\nRequest-Id: 1",                                                          // no blank line
		"MOO/1 COMPLETE Success\nbad header\n\n",                                                         // bad header
	} {
		if _, err := parseMessage([]byte(bad)); err == nil {
			t.Errorf("parse(%q) = nil error", bad)
		}
	}
}

// TestApprovalAndToken checks that the register request waits until the
// extension is enabled in Roon, that commands fail at once until then, and
// that the token is saved and sent on the next start.
func TestApprovalAndToken(t *testing.T) {
	f := newFakeCore(t)
	addr := startFake(t, f)
	dir := t.TempDir()
	l := &logs{}
	z, _ := startZone(t, addr, "Kitchen", dir, l)

	waitFor(t, "the register request", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.registers) == 1 })
	if f.registers[0] != "" {
		t.Errorf("first register has the token %q", f.registers[0])
	}
	if s := z.State(); s.Online || s.Observed {
		t.Errorf("state before approval = %+v", s)
	}
	start := time.Now()
	if err := z.Media(context.Background(), device.MediaPlayPause); !errors.Is(err, ErrNotConnected) {
		t.Errorf("Media before approval = %v, want ErrNotConnected", err)
	}
	if err := z.VolumeStep(context.Background(), true); !errors.Is(err, ErrNotConnected) {
		t.Errorf("VolumeStep before approval = %v", err)
	}
	if _, _, err := z.Image(context.Background(), "img-kob", 100, 100); !errors.Is(err, ErrNotConnected) {
		t.Errorf("Image before approval = %v", err)
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("the commands before approval took %s", d)
	}
	waitFor(t, "the waiting message", func() bool { return l.count("waiting for approval in Roon → Settings → Extensions") == 1 })
	if !<-f.pingOK {
		t.Error("the extension did not answer the ping of the Core with Success")
	}

	f.approve()
	waitFor(t, "registration", func() bool { return z.State().Online })
	b, err := os.ReadFile(filepath.Join(dir, tokenFile))
	if err != nil || !strings.Contains(string(b), fakeToken) || !strings.Contains(string(b), "c0re-1d") {
		t.Fatalf("token file = %s, %v", b, err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, tokenFile)); fi.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %v", fi.Mode())
	}
	if l.count("waiting for approval") != 1 {
		t.Errorf("the waiting message was logged %d times", l.count("waiting for approval"))
	}

	// A new start with the same state sends the token, and the Core
	// registers it with no new approval.
	f2 := newFakeCore(t)
	z2, _ := startZone(t, startFake(t, f2), "Kitchen", dir, &logs{})
	waitFor(t, "registration with the token", func() bool { return z2.State().Online })
	f2.mu.Lock()
	defer f2.mu.Unlock()
	if len(f2.registers) != 1 || f2.registers[0] != fakeToken {
		t.Errorf("registers = %q, want the saved token", f2.registers)
	}
}

// TestNowPlayingAndVolume checks the mapping of the zone to the state.
func TestNowPlayingAndVolume(t *testing.T) {
	_, z, _ := approvedZone(t)
	s := z.State()
	if !s.Online || !s.Observed || s.Power != device.PowerOn {
		t.Errorf("state = %+v", s)
	}
	n := s.Now
	if n == nil {
		t.Fatal("no now playing")
	}
	if n.Title != "So What" || n.Subtitle != "Miles Davis" || !n.Playing || n.Position != 12 || n.Duration != 545 || n.Art != "/art/roon/img-kob" {
		t.Errorf("now = %+v", *n)
	}
	if time.Since(n.Since) > 10*time.Second || n.Since.IsZero() {
		t.Errorf("since = %v", n.Since)
	}
	// The first output with volume is the amp: -20 dB of -80 to 0 is 75.
	if s.Volume == nil || *s.Volume != (device.Volume{Level: 75, Muted: false}) {
		t.Errorf("volume = %+v", s.Volume)
	}
}

func TestLevel(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		v    *volume
		want *device.Volume
	}{
		{nil, nil},
		{&volume{Type: "incremental"}, nil},
		{&volume{Type: "number", Min: 0, Max: 100, Value: f(33)}, &device.Volume{Level: 33}},
		{&volume{Type: "db", Min: -64, Max: 0, Value: f(-64), IsMuted: true}, &device.Volume{Level: 0, Muted: true}},
		{&volume{Type: "number", Min: 0, Max: 50, Value: f(60)}, &device.Volume{Level: 100}},
		{&volume{Type: "number", Min: 5, Max: 5, Value: f(5)}, nil},
	} {
		got := level(c.v)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("level(%+v) = %+v, want %+v", c.v, got, c.want)
		}
	}
}

// TestZoneChanges checks that the subscription changes the state, and that
// changed is called for a real change only.
func TestZoneChanges(t *testing.T) {
	f, z, n := approvedZone(t)

	// Pause, with a new track and a muted amp.
	k := kitchen()
	k["state"] = "paused"
	np := k["now_playing"].(map[string]any)
	np["three_line"] = map[string]any{"line1": "Freddie Freeloader", "line2": "Miles Davis"}
	np["seek_position"] = 0
	delete(np, "image_key")
	k["outputs"].([]any)[1].(map[string]any)["volume"].(map[string]any)["is_muted"] = true
	before := n.Load()
	f.change(map[string]any{"zones_changed": []any{k}})
	waitFor(t, "the change", func() bool { s := z.State(); return s.Now != nil && !s.Now.Playing })
	s := z.State()
	if s.Now.Title != "Freddie Freeloader" || s.Now.Art != "" || s.Now.Position != 0 || !s.Volume.Muted {
		t.Errorf("state after the change = %+v %+v", *s.Now, *s.Volume)
	}
	if n.Load() <= before {
		t.Error("changed was not called")
	}

	// A seek report while paused that does not move is not a change.
	before = n.Load()
	f.change(map[string]any{"zones_seek_changed": []any{map[string]any{"zone_id": "1601bb42", "seek_position": 0}}})
	// A seek far away is a change.
	f.change(map[string]any{"zones_seek_changed": []any{map[string]any{"zone_id": "1601bb42", "seek_position": 200}}})
	waitFor(t, "the seek", func() bool { return z.State().Now.Position == 200 })
	if got := n.Load() - before; got != 1 {
		t.Errorf("changed was called %d times for the seeks, want 1", got)
	}

	// A change of another zone is not a change.
	before = n.Load()
	f.change(map[string]any{"zones_changed": []any{map[string]any{"zone_id": "1601cc77", "display_name": "Living Room", "state": "playing"}}})
	// The zone ends.
	f.change(map[string]any{"zones_removed": []any{"1601bb42"}})
	waitFor(t, "the zone removed", func() bool { return !z.State().Observed })
	s = z.State()
	if !s.Online || s.Power != device.PowerUnknown || s.Now != nil || s.Volume != nil {
		t.Errorf("state with no zone = %+v", s)
	}
	if got := n.Load() - before; got != 1 {
		t.Errorf("changed was called %d times, want 1", got)
	}
	if err := z.Media(context.Background(), device.MediaNext); !errors.Is(err, ErrNoZone) {
		t.Errorf("Media with no zone = %v", err)
	}

	// The zone comes back.
	f.change(map[string]any{"zones_added": []any{kitchen()}})
	waitFor(t, "the zone added", func() bool { return z.State().Observed })
}

// TestZoneMissing checks a zone name that the Core does not have.
func TestZoneMissing(t *testing.T) {
	f := newFakeCore(t)
	f.approved = true
	z, _ := startZone(t, startFake(t, f), "Garage", t.TempDir(), &logs{})
	waitFor(t, "the subscription", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.subscribes == 1 })
	waitFor(t, "online", func() bool { return z.State().Online })
	if s := z.State(); s.Observed || s.Now != nil {
		t.Errorf("state = %+v", s)
	}
}

func TestTransport(t *testing.T) {
	f, z, _ := approvedZone(t)
	ctx := context.Background()
	for _, a := range []device.Media{device.MediaPlayPause, device.MediaNext, device.MediaPrevious} {
		if err := z.Media(ctx, a); err != nil {
			t.Errorf("Media(%s) = %v", a, err)
		}
	}
	if err := z.Media(ctx, "rewind"); err == nil {
		t.Error("Media(rewind) = nil error")
	}
	if err := z.VolumeStep(ctx, true); err != nil {
		t.Error(err)
	}
	if err := z.VolumeStep(ctx, false); err != nil {
		t.Error(err)
	}
	if err := z.SetMute(ctx, true); err != nil {
		t.Error(err)
	}
	if err := z.SetMute(ctx, false); err != nil {
		t.Error(err)
	}
	if err := z.Seek(ctx, 61.4); err != nil {
		t.Error(err)
	}
	want := []string{
		"control control=playpause zone_or_output_id=1601bb42",
		"control control=next zone_or_output_id=1601bb42",
		"control control=previous zone_or_output_id=1601bb42",
		"change_volume how=relative_step output_id=out-amp value=1",
		"change_volume how=relative_step output_id=out-sub value=1",
		"change_volume how=relative_step output_id=out-amp value=-1",
		"change_volume how=relative_step output_id=out-sub value=-1",
		"mute how=mute output_id=out-amp",
		"mute how=mute output_id=out-sub",
		"mute how=unmute output_id=out-amp",
		"mute how=unmute output_id=out-sub",
		"seek how=absolute seconds=61 zone_or_output_id=1601bb42",
	}
	if got := byOutput(f.lastRequests()); !slices.Equal(got, want) {
		t.Errorf("requests =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestImage(t *testing.T) {
	f, z, _ := approvedZone(t)
	ctx := context.Background()
	ct, b, err := z.Image(ctx, "img-kob", 300, 200)
	if err != nil || ct != "image/jpeg" || string(b) != fakeJPEG {
		t.Errorf("Image = %q, %q, %v", ct, b, err)
	}
	if _, _, err := z.Image(ctx, "img-kob", 0, 0); err != nil {
		t.Error(err)
	}
	if _, _, err := z.Image(ctx, "img-none", 300, 300); err == nil {
		t.Error("Image of a key with no image = nil error")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	want := []string{"img-kob fit 300x200 image/jpeg", "img-kob <nil> <nil>x<nil> image/jpeg", "img-none fit 300x300 image/jpeg"}
	if !slices.Equal(f.images, want) {
		t.Errorf("images = %q, want %q", f.images, want)
	}
}

// TestReconnect checks that the Zone connects again after the connection
// ends, subscribes again, and is offline in between.
func TestReconnect(t *testing.T) {
	f, z, n := approvedZone(t)
	before := n.Load()
	f.drop()
	waitFor(t, "offline", func() bool { return !z.State().Online })
	if s := z.State(); s.Observed || s.Now != nil {
		t.Errorf("state offline = %+v", s)
	}
	if err := z.Media(context.Background(), device.MediaNext); !errors.Is(err, ErrNotConnected) {
		t.Errorf("Media offline = %v", err)
	}
	waitFor(t, "the zone again", func() bool { return z.State().Observed })
	if n.Load()-before < 2 {
		t.Errorf("changed was called %d times, want 2 or more", n.Load()-before)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subscribes != 2 || len(f.registers) != 2 {
		t.Errorf("subscribes = %d, registers = %d, want 2 and 2", f.subscribes, len(f.registers))
	}
	if f.registers[1] != fakeToken {
		t.Errorf("the second register has the token %q", f.registers[1])
	}
}

// TestStateCopy checks that State returns a copy that the caller can keep.
func TestStateCopy(t *testing.T) {
	_, z, _ := approvedZone(t)
	z.mu.Lock()
	s := z.state
	z.mu.Unlock()
	got := z.State()
	if got.Now == s.Now {
		t.Error("State returns the pointer of the Zone, not a copy")
	}
}

// TestMissingZoneLogsNames: with no zone of the name, the zone logs the
// names that the Core has, once for each set of names.
func TestMissingZoneLogsNames(t *testing.T) {
	var logs []string
	z := New("music", "", "Home Audio", t.TempDir(), func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	body := []byte(`{"zones":[{"zone_id":"1","display_name":"Living Room"},{"zone_id":"2","display_name":"Kitchen"}]}`)
	for i := 0; i < 2; i++ {
		if err := z.apply(&message{verb: "CONTINUE", name: "Subscribed", contentType: "application/json", body: body}); err != nil {
			t.Fatal(err)
		}
	}
	if len(logs) != 1 || !strings.Contains(logs[0], `no zone named "Home Audio"`) || !strings.Contains(logs[0], `"Kitchen", "Living Room"`) {
		t.Fatalf("logs = %q", logs)
	}
}

// TestZoneByGroupOrOutput: a zone is found by its name, by a group named
// for it, or by one of its outputs.
func TestZoneByGroupOrOutput(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"exact", `{"zones":[{"zone_id":"1","display_name":"Home Audio"}]}`},
		{"group", `{"zones":[{"zone_id":"1","display_name":"Home Audio + 2"}]}`},
		{"output", `{"zones":[{"zone_id":"1","display_name":"Kitchen + 1","outputs":[{"output_id":"a","display_name":"Kitchen"},{"output_id":"b","display_name":"Home Audio"}]}]}`},
	} {
		z := New("music", "", "Home Audio", t.TempDir(), nil)
		if err := z.apply(&message{verb: "CONTINUE", name: "Subscribed", contentType: "application/json", body: []byte(c.body)}); err != nil {
			t.Fatal(err)
		}
		z.mu.Lock()
		got := z.target()
		z.mu.Unlock()
		if got == nil {
			t.Errorf("%s: no zone", c.name)
		}
	}
}

// TestSetVolume: the zone shows the level of the Amp (-20 dB of -80..0 is
// 75). A set to 80 moves each output by 5, in its own scale, as one
// absolute change: the Amp to -16 dB, the Sub from 50 to 55.
func TestSetVolume(t *testing.T) {
	f, z, _ := approvedZone(t)
	if l := z.State().Volume.Level; l != 75 {
		t.Fatalf("shown level = %d, want 75", l)
	}
	if err := z.SetVolume(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"change_volume how=absolute output_id=out-amp value=-16",
		"change_volume how=absolute output_id=out-sub value=55",
	}
	got := f.lastRequests()
	slices.Sort(got) // one request for each output, at the same time
	if !slices.Equal(got, want) {
		t.Errorf("requests =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// byOutput sorts each run of requests that differ only in output_id: the
// Zone sends them to the outputs at the same time, in no order.
func byOutput(reqs []string) []string {
	out := slices.Clone(reqs)
	same := func(a, b string) bool {
		re := regexp.MustCompile(`output_id=\S+`)
		return strings.Contains(a, "output_id=") && re.ReplaceAllString(a, "") == re.ReplaceAllString(b, "")
	}
	for i := 0; i < len(out); {
		j := i + 1
		for j < len(out) && same(out[i], out[j]) {
			j++
		}
		slices.Sort(out[i:j])
		i = j
	}
	return out
}
