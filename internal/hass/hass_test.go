package hass

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/jellyfin"
)

// fakeHA is a Home Assistant WebSocket API with one soundbar.
type fakeHA struct {
	mu    sync.Mutex
	calls []map[string]any
	push  chan map[string]any
}

func (f *fakeHA) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := r.Context()
	send := func(v any) { b, _ := json.Marshal(v); c.Write(ctx, websocket.MessageText, b) }
	send(map[string]any{"type": "auth_required"})
	var m map[string]any
	read := func() bool {
		_, b, err := c.Read(ctx)
		if err != nil {
			return false
		}
		m = nil
		json.Unmarshal(b, &m)
		return true
	}
	if !read() || m["access_token"] != "tok" {
		send(map[string]any{"type": "auth_invalid"})
		return
	}
	send(map[string]any{"type": "auth_ok"})
	go func() {
		for ev := range f.push {
			send(map[string]any{"type": "event", "event": map[string]any{"data": ev}})
		}
	}()
	for read() {
		id := m["id"]
		switch m["type"] {
		case "get_states":
			send(map[string]any{"id": id, "type": "result", "success": true, "result": []any{
				map[string]any{"entity_id": "media_player.bar", "state": "on", "attributes": map[string]any{
					"source": "HDMI 1", "volume_level": 0.32, "is_volume_muted": false}},
				map[string]any{"entity_id": "media_player.box", "state": "on", "attributes": map[string]any{
					"app_name": "com.google.android.youtube.tv"}},
				map[string]any{"entity_id": "media_player.box_cast", "state": "playing", "attributes": map[string]any{
					"app_name": "YouTube", "media_title": "A film", "media_artist": "A channel", "media_position": 60.0, "media_duration": 600.0, "entity_picture": "https://i.ytimg.com/vi/x/maxresdefault.jpg"}},
			}})
		case "call_service":
			f.mu.Lock()
			f.calls = append(f.calls, m)
			f.mu.Unlock()
			send(map[string]any{"id": id, "type": "result", "success": true})
		default:
			send(map[string]any{"id": id, "type": "result", "success": true})
		}
	}
}

func TestDeviceStateAndCommands(t *testing.T) {
	f := &fakeHA{push: make(chan map[string]any, 4)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := NewClient(srv.URL, "tok", t.Logf)
	d := NewDevice("soundbar", config.Device{MediaPlayer: "media_player.bar", Inputs: map[string]string{"shield": "HDMI 1", "xbox": "HDMI 2"}}, c)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan struct{}, 16)
	go d.Run(ctx, func() { changed <- struct{}{} })
	go c.Run(ctx)

	waitFor := func(cond func(device.State) bool) device.State {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			if s := d.State(); cond(s) {
				return s
			}
			// Poll too: the client can connect before d.Run watches it.
			select {
			case <-changed:
			case <-time.After(10 * time.Millisecond):
			case <-deadline:
				t.Fatalf("state never matched: %+v", d.State())
			}
		}
	}
	s := waitFor(func(s device.State) bool { return s.Online })
	if s.Power != device.PowerOn || s.Input != "shield" || s.Volume.Level != 32 || !s.Observed {
		t.Errorf("state = %+v", s)
	}

	f.push <- map[string]any{"entity_id": "media_player.bar", "new_state": map[string]any{"state": "on", "attributes": map[string]any{"source": "HDMI 2"}}}
	waitFor(func(s device.State) bool { return s.Input == "xbox" })

	if err := d.SetInput(ctx, "xbox"); err != nil {
		t.Fatal(err)
	}
	if err := d.VolumeStep(ctx, true); err != nil {
		t.Fatal(err)
	}
	f.waitCalls(t, 2)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 2 || f.calls[0]["service"] != "select_source" || f.calls[1]["service"] != "volume_up" {
		t.Fatalf("calls = %v", f.calls)
	}
	data := f.calls[0]["service_data"].(map[string]any)
	if data["source"] != "HDMI 2" {
		t.Errorf("source = %v", data["source"])
	}
}

// TestNowPlayer reads what plays now from the second entity.
func TestNowPlayer(t *testing.T) {
	f := &fakeHA{push: make(chan map[string]any, 4)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := NewClient(srv.URL, "tok", t.Logf)
	d := NewDevice("shield", config.Device{MediaPlayer: "media_player.box", NowPlayer: "media_player.box_cast"}, c)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx, func() {})
	go c.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for !d.State().Online && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	s := d.State()
	if s.Now == nil || s.Now.Title != "A film" || s.Now.Subtitle != "A channel" || !s.Now.Playing || s.App != "YouTube" || s.Now.Art != "https://i.ytimg.com/vi/x/maxresdefault.jpg" {
		t.Fatalf("state = %+v, now = %+v", s, s.Now)
	}
}

func TestKeyPresets(t *testing.T) {
	if keyPresets["tv-box"][device.KeySelect] != "DPAD_CENTER" || keyPresets["console"][device.KeyBack] != "B" {
		t.Fatal("key presets changed")
	}
}

func TestOfflineFailsFast(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "tok", t.Logf)
	d := NewDevice("x", config.Device{MediaPlayer: "media_player.x"}, c)
	start := time.Now()
	if err := d.VolumeStep(context.Background(), true); err == nil {
		t.Fatal("no error while offline")
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Error("an offline command waited")
	}
}

func TestArtURL(t *testing.T) {
	for _, c := range []struct {
		attrs map[string]any
		want  string
	}{
		{map[string]any{"entity_picture": "/api/media_player_proxy/media_player.x?token=a&cache=b"}, "/art/hass?p=%2Fapi%2Fmedia_player_proxy%2Fmedia_player.x%3Ftoken%3Da%26cache%3Db"},
		{map[string]any{"entity_picture": "https://i.ytimg.com/vi/x/hq.jpg"}, "https://i.ytimg.com/vi/x/hq.jpg"},
		{map[string]any{"entity_picture": "http://i.ytimg.com/vi/x/hq.jpg"}, "https://i.ytimg.com/vi/x/hq.jpg"},
		{map[string]any{"entity_picture_local": "/api/media_player_proxy/media_player.x?token=a"}, "/art/hass?p=%2Fapi%2Fmedia_player_proxy%2Fmedia_player.x%3Ftoken%3Da"},
		{map[string]any{}, ""},
		{map[string]any{"app_name": "YouTube", "media_content_id": "dQw4w9WgXcQ"}, "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"},
		{map[string]any{"app_name": "YouTube", "media_content_id": "not a video id"}, ""},
		{map[string]any{"app_name": "Netflix", "media_content_id": "dQw4w9WgXcQ"}, ""},
		{map[string]any{"app_id": "233637DE", "media_content_id": "dQw4w9WgXcQ"}, "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"},
		{map[string]any{"media_content_id": "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=10"}, "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"},
		{map[string]any{"media_content_id": "https://youtu.be/dQw4w9WgXcQ"}, "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"},
		{map[string]any{"media_content_id": "https://m.youtube.com/shorts/dQw4w9WgXcQ"}, "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"},
		{map[string]any{"media_content_id": "https://example.com/watch?v=dQw4w9WgXcQ"}, ""},
	} {
		if got := artURL(c.attrs); got != c.want {
			t.Errorf("artURL(%v) = %q, want %q", c.attrs, got, c.want)
		}
	}
}

// TestKeyHasNoDelay: a key goes with delay_secs 0, or Home Assistant waits
// 0.4 s after it before the call ends, and the next key waits too.
func TestKeyHasNoDelay(t *testing.T) {
	f := &fakeHA{push: make(chan map[string]any, 4)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := NewClient(srv.URL, "tok", t.Logf)
	d := NewDevice("shield", config.Device{Kind: "tv-box", Remote: "remote.shield"}, c)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for !c.Online() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if err := d.Key(ctx, device.KeyUp, device.Tap); err != nil {
		t.Fatal(err)
	}
	f.waitCalls(t, 1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 || f.calls[0]["service"] != "send_command" {
		t.Fatalf("calls = %v", f.calls)
	}
	if v, ok := f.calls[0]["service_data"].(map[string]any)["delay_secs"]; !ok || v != float64(0) {
		t.Errorf("delay_secs = %v, want 0", v)
	}
}

// waitCalls waits until the fake has n calls: a fired call does not wait
// for the fake to read it.
func (f *fakeHA) waitCalls(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		got := len(f.calls)
		f.mu.Unlock()
		if got >= n {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("fewer than %d calls", n)
}

// TestJellyfinNowPlaying: while the Jellyfin client of the device plays,
// what plays comes from Jellyfin, with its art and position.
func TestJellyfinNowPlaying(t *testing.T) {
	jsrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"Id":"s1","DeviceName":"SHIELD","Client":"Moonfin","NowPlayingItem":{"Id":"m1","Name":"Arrival","Type":"Movie","ProductionYear":2016,"RunTimeTicks":69600000000,"ImageTags":{"Primary":"p1"}},"PlayState":{"PositionTicks":12000000000,"IsPaused":true}}]`))
	}))
	defer jsrv.Close()
	f := &fakeHA{push: make(chan map[string]any, 4)}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := NewClient(srv.URL, "tok", t.Logf)
	d := NewDevice("shield", config.Device{MediaPlayer: "media_player.bar"}, c)
	jf := jellyfin.New(jsrv.URL, "k", "shield", t.Logf)
	d.SetJellyfin(jf)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	go d.Run(ctx, func() {})
	go jf.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if n := d.State().Now; n != nil && n.Title == "Arrival" {
			if n.Subtitle != "2016" || n.Playing || n.Position != 1200 || n.Art != "/art/jellyfin/m1/p1" {
				t.Errorf("now = %+v", n)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("now = %+v", d.State().Now)
}

// TestCoverTilt: a cover that only tilts (supported_features 16|32|64|128)
// gets open_cover_tilt; a cover that opens gets open_cover.
func TestCoverTilt(t *testing.T) {
	c := NewClient("http://127.0.0.1:1", "tok", t.Logf)
	c.mu.Lock()
	c.entities = map[string]Entity{
		"cover.tilt":  {State: "closed", Attributes: map[string]any{"supported_features": 240.0}},
		"cover.blind": {State: "closed", Attributes: map[string]any{"supported_features": 15.0}},
	}
	c.mu.Unlock()
	for _, x := range []struct{ entity, action, want string }{
		{"cover.tilt", "open", "open_cover_tilt"},
		{"cover.tilt", "close", "close_cover_tilt"},
		{"cover.tilt", "stop", "stop_cover_tilt"},
		{"cover.blind", "open", "open_cover"},
		{"cover.blind", "close", "close_cover"},
		{"cover.none", "open", "open_cover"},
	} {
		if got := c.coverService(x.entity, x.action, map[string]string{"open": "open_cover", "close": "close_cover", "stop": "stop_cover"}[x.action]); got != x.want {
			t.Errorf("%s %s = %s, want %s", x.entity, x.action, got, x.want)
		}
	}
}
