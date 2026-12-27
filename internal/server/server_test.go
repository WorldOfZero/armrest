package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/runewake2/armrest/internal/demo"
	"github.com/runewake2/armrest/internal/room"
	"github.com/runewake2/armrest/internal/web"
)

func demoServer(t *testing.T) (*httptest.Server, map[string]interface{ Keys() []string }) {
	t.Helper()
	cfg, devs, fakes := demo.Room()
	for _, f := range fakes {
		f.Delay, f.Warm = time.Millisecond, 10*time.Millisecond
	}
	r := room.New(cfg, devs, demo.NewScener(), t.Logf)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go r.Run(ctx)
	s := &Server{Room: r, App: web.Build(), Version: "test", Art: map[string]ArtFunc{"demo": demo.Art}, Logf: t.Logf}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	keys := map[string]interface{ Keys() []string }{}
	for id, f := range fakes {
		keys[id] = f
	}
	return srv, keys
}

func TestDemoServes(t *testing.T) {
	srv, keys := demoServer(t)
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "armrest") {
		t.Fatalf("GET /: %s", resp.Status)
	}
	for _, p := range []string{"/sw.js", "/manifest.webmanifest", "/icon.svg", "/art/demo/x", "/healthz"} {
		resp, err := http.Get(srv.URL + p)
		if err != nil || resp.StatusCode != 200 {
			t.Errorf("GET %s: %v %v", p, err, resp.Status)
		}
		resp.Body.Close()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	read := func() map[string]any {
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		return m
	}
	if m := read(); m["t"] != "hello" || m["app"] != web.Build().Version {
		t.Fatalf("first message = %v, want hello with the app version", m)
	}
	m := read()
	if m["t"] != "state" {
		t.Fatalf("second message = %v", m)
	}
	st := m["s"].(map[string]any)
	if st["activity"] != "shield" {
		t.Errorf("activity = %v, want shield", st["activity"])
	}

	start := time.Now()
	c.Write(ctx, websocket.MessageText, []byte(`{"t":"k","n":7,"k":"up","p":"tap"}`))
	for {
		m := read()
		if m["t"] == "ack" {
			if m["n"].(float64) != 7 {
				t.Fatalf("ack n = %v", m["n"])
			}
			break
		}
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("ack took %v", d)
	}
	time.Sleep(20 * time.Millisecond)
	if got := keys["shield"].Keys(); len(got) != 1 || got[0] != "up/tap" {
		t.Errorf("shield keys = %v", got)
	}
}
