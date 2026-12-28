package ambeo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

// fakeBar is the HTTP API of a soundbar, with an event queue.
type fakeBar struct {
	mu     sync.Mutex
	values map[string]map[string]any
	events chan map[string]any
	sets   []string
	hang   bool // a poll waits until the client gives up
	polls  int
}

func newFakeBar() *fakeBar {
	return &fakeBar{
		values: map[string]map[string]any{
			pathVolume: {"i32_": 40},
			pathMute:   {"bool_": false},
			pathPower:  {"powerTarget": map[string]any{"target": "online"}},
			pathInput:  {"i32_": 0},
		},
		events: make(chan map[string]any, 16),
	}
}

func (f *fakeBar) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch r.URL.Path {
	case "/api/event/modifyQueue":
		var subs []map[string]string
		if json.Unmarshal([]byte(q.Get("subscribe")), &subs) != nil || len(subs) == 0 {
			http.Error(w, "bad subscribe", 400)
			return
		}
		json.NewEncoder(w).Encode("{queue-1}")
	case "/api/event/pollQueue":
		if q.Get("queueId") != "{queue-1}" {
			http.Error(w, "no queue", 404)
			return
		}
		f.mu.Lock()
		f.polls++
		hang := f.hang
		f.mu.Unlock()
		if hang {
			<-r.Context().Done()
			return
		}
		select {
		case e := <-f.events:
			json.NewEncoder(w).Encode([]any{e})
		case <-time.After(200 * time.Millisecond):
			w.Write([]byte("[]"))
		case <-r.Context().Done():
		}
	case "/api/getData":
		f.mu.Lock()
		v, ok := f.values[q.Get("path")]
		f.mu.Unlock()
		if !ok {
			http.Error(w, "no path", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"value": v})
	case "/api/setData":
		var v map[string]any
		if q.Get("roles") != "value" || json.Unmarshal([]byte(q.Get("value")), &v) != nil {
			http.Error(w, "bad value", 400)
			return
		}
		f.mu.Lock()
		f.sets = append(f.sets, q.Get("path")+"="+q.Get("value"))
		f.mu.Unlock()
		w.Write([]byte("null"))
	default:
		http.NotFound(w, r)
	}
}

func run(t *testing.T, f *fakeBar, opts ...func(*Device)) *Device {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	d := New("soundbar", strings.TrimPrefix(srv.URL, "http://"), map[string]string{"shield": "hdmi1", "xbox": "HDMI 2"}, t.Logf)
	for _, o := range opts {
		o(d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go d.Run(ctx, func() {})
	waitState(t, d, func(s device.State) bool { return s.Observed })
	return d
}

func waitState(t *testing.T, d *Device, ok func(device.State) bool) device.State {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s := d.State(); ok(s) {
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("state never matched: %+v", d.State())
	return device.State{}
}

func TestStateAndEvents(t *testing.T) {
	f := newFakeBar()
	d := run(t, f)
	s := d.State()
	if !s.Online || s.Power != device.PowerOn || s.Input != "shield" || s.Volume == nil || s.Volume.Level != 20 || s.Volume.Muted {
		t.Fatalf("state = %+v, volume = %+v", s, s.Volume)
	}
	f.events <- map[string]any{"itemType": "update", "path": pathInput, "itemValue": map[string]any{"type": "i32_", "i32_": 1}}
	waitState(t, d, func(s device.State) bool { return s.Input == "xbox" })
	f.events <- map[string]any{"itemType": "update", "path": pathPower, "itemValue": map[string]any{"type": "powerTarget", "powerTarget": map[string]any{"target": "networkStandby"}}}
	waitState(t, d, func(s device.State) bool { return s.Power == device.PowerOff })
}

func TestCommands(t *testing.T) {
	f := newFakeBar()
	d := run(t, f)
	ctx := context.Background()
	for _, step := range []func() error{
		func() error { return d.VolumeStep(ctx, true) },
		func() error { return d.VolumeStep(ctx, true) },
		func() error { return d.SetMute(ctx, true) },
		func() error { return d.SetInput(ctx, "xbox") },
		func() error { return d.SetPower(ctx, false) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	if lvl := d.State().Volume.Level; lvl != 22 {
		t.Errorf("level = %d after two steps up, want 22", lvl)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	want := []string{
		`player:volume={"i32_":42,"type":"i32_"}`,
		`player:volume={"i32_":44,"type":"i32_"}`,
		`settings:/mediaPlayer/mute={"bool_":true,"type":"bool_"}`,
		`espresso:audioInputID={"i32_":1,"type":"i32_"}`,
		`espresso:appRequestedStandby={"bool_":true,"type":"bool_"}`,
	}
	if strings.Join(f.sets, "\n") != strings.Join(want, "\n") {
		t.Errorf("sets =\n%s\nwant\n%s", strings.Join(f.sets, "\n"), strings.Join(want, "\n"))
	}
}

// TestSetVolume: a level is the level of the display, half of
// player:volume. The bar is at 20; a set to 21 is player:volume 42, not
// 21 (which the display shows as 10).
func TestSetVolume(t *testing.T) {
	f := newFakeBar()
	d := run(t, f)
	if err := d.SetVolume(context.Background(), 21); err != nil {
		t.Fatal(err)
	}
	if lvl := d.State().Volume.Level; lvl != 21 {
		t.Errorf("level = %d, want 21", lvl)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if got := strings.Join(f.sets, "\n"); got != `player:volume={"i32_":42,"type":"i32_"}` {
		t.Errorf("sets = %s", got)
	}
}

// TestSlowPollStaysOnline: a poll that ends with a client timeout is no
// change, not an error, so the soundbar stays online.
func TestSlowPollStaysOnline(t *testing.T) {
	f := newFakeBar()
	f.hang = true
	d := run(t, f, func(d *Device) { d.poll.Timeout = 50 * time.Millisecond })
	time.Sleep(300 * time.Millisecond)
	if s := d.State(); !s.Online || !s.Observed {
		t.Fatalf("state = %+v after slow polls, want online", s)
	}
	f.mu.Lock()
	polls := f.polls
	f.mu.Unlock()
	if polls < 2 {
		t.Errorf("polls = %d, want the poll repeated", polls)
	}
}

func TestOfflineFailsFast(t *testing.T) {
	d := New("soundbar", "127.0.0.1:1", nil, t.Logf)
	if err := d.VolumeStep(context.Background(), true); err == nil {
		t.Fatal("no error while offline")
	}
}
