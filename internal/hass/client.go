// Package hass is the Home Assistant adapter. One Client keeps one
// WebSocket to Home Assistant, with a cache of the entities that the
// devices of the room use. A device is a media_player entity, a remote
// entity, or both.
package hass

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Entity is the state of one entity.
type Entity struct {
	State      string         `json:"state"`
	Attributes map[string]any `json:"attributes"`
}

// Client is a connection to Home Assistant.
type Client struct {
	base  string // http(s)://host:port
	token string
	logf  func(string, ...any)

	mu       sync.Mutex
	conn     *websocket.Conn
	nextID   int
	pending  map[int]chan result
	entities map[string]Entity
	watch    map[string][]func()
	online   bool
	onlineCb []func()
}

type result struct {
	Success bool            `json:"success"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// NewClient returns a client for Home Assistant at base, such as
// http://homeassistant.local:8123.
func NewClient(base, token string, logf func(string, ...any)) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"), token: token, logf: logf,
		pending: map[int]chan result{}, entities: map[string]Entity{}, watch: map[string][]func(){},
	}
}

// Watch calls f after each change of the entity, and after each change of
// the connection.
func (c *Client) Watch(entity string, f func()) {
	c.mu.Lock()
	c.watch[entity] = append(c.watch[entity], f)
	c.onlineCb = append(c.onlineCb, f)
	c.mu.Unlock()
}

// Get returns the cached entity.
func (c *Client) Get(entity string) (Entity, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entities[entity]
	return e, ok
}

// Online tells that the WebSocket is connected and authenticated.
func (c *Client) Online() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.online
}

// Run connects, and reconnects after each failure, until ctx ends.
func (c *Client) Run(ctx context.Context) {
	backoff := 100 * time.Millisecond
	for ctx.Err() == nil {
		start := time.Now()
		err := c.session(ctx)
		c.setOnline(false)
		if ctx.Err() != nil {
			return
		}
		c.logf("hass: %v", err)
		if time.Since(start) > 30*time.Second {
			backoff = 100 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

func (c *Client) setOnline(on bool) {
	c.mu.Lock()
	changed := c.online != on
	c.online = on
	cbs := append([]func(){}, c.onlineCb...)
	if !on {
		for id, ch := range c.pending {
			ch <- result{Error: &struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}{"disconnected", "the connection to Home Assistant closed"}}
			delete(c.pending, id)
		}
		c.conn = nil
	}
	c.mu.Unlock()
	if changed {
		for _, f := range cbs {
			f()
		}
	}
}

type inMsg struct {
	ID      int             `json:"id"`
	Type    string          `json:"type"`
	Success bool            `json:"success"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
	Event   *struct {
		Data struct {
			EntityID string  `json:"entity_id"`
			NewState *Entity `json:"new_state"`
		} `json:"data"`
	} `json:"event"`
}

func (c *Client) session(ctx context.Context) error {
	u, err := url.Parse(c.base)
	if err != nil {
		return err
	}
	u.Scheme = map[string]string{"https": "wss"}[u.Scheme]
	if u.Scheme == "" {
		u.Scheme = "ws"
	}
	u.Path = "/api/websocket"
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dctx, u.String(), nil)
	cancel()
	if err != nil {
		return err
	}
	conn.SetReadLimit(64 << 20)
	defer conn.CloseNow()

	// Authentication: auth_required, auth, auth_ok.
	var m inMsg
	if err := readJSON(ctx, conn, &m); err != nil || m.Type != "auth_required" {
		return fmt.Errorf("no auth_required: %v", err)
	}
	if err := writeJSON(ctx, conn, map[string]any{"type": "auth", "access_token": c.token}); err != nil {
		return err
	}
	if err := readJSON(ctx, conn, &m); err != nil {
		return err
	}
	if m.Type != "auth_ok" {
		return fmt.Errorf("authentication failed: %s", m.Type)
	}

	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()

	errc := make(chan error, 1)
	go func() { errc <- c.readLoop(ctx, conn) }()

	if _, err := c.call(ctx, map[string]any{"type": "subscribe_events", "event_type": "state_changed"}); err != nil {
		return err
	}
	raw, err := c.call(ctx, map[string]any{"type": "get_states"})
	if err != nil {
		return err
	}
	var states []struct {
		EntityID string `json:"entity_id"`
		Entity
	}
	if err := json.Unmarshal(raw, &states); err != nil {
		return err
	}
	c.mu.Lock()
	for _, s := range states {
		if _, ok := c.watch[s.EntityID]; ok {
			c.entities[s.EntityID] = s.Entity
		}
	}
	c.mu.Unlock()
	c.setOnline(true)
	c.logf("hass: connected")

	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case err := <-errc:
			return err
		case <-ctx.Done():
			return ctx.Err()
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, err := c.call(pctx, map[string]any{"type": "ping"})
			cancel()
			if err != nil {
				return fmt.Errorf("ping: %w", err)
			}
		}
	}
}

func (c *Client) readLoop(ctx context.Context, conn *websocket.Conn) error {
	for {
		var m inMsg
		if err := readJSON(ctx, conn, &m); err != nil {
			return err
		}
		switch m.Type {
		case "result", "pong":
			c.mu.Lock()
			ch := c.pending[m.ID]
			delete(c.pending, m.ID)
			c.mu.Unlock()
			if ch != nil {
				r := result{Success: m.Success || m.Type == "pong", Result: m.Result}
				if len(m.Error) > 0 {
					json.Unmarshal(m.Error, &r.Error)
				}
				ch <- r
			}
		case "event":
			if m.Event == nil {
				continue
			}
			id := m.Event.Data.EntityID
			c.mu.Lock()
			cbs, watched := c.watch[id]
			if watched {
				if m.Event.Data.NewState == nil {
					delete(c.entities, id)
				} else {
					c.entities[id] = *m.Event.Data.NewState
				}
			}
			cbs = append([]func(){}, cbs...)
			c.mu.Unlock()
			for _, f := range cbs {
				f()
			}
		}
	}
}

// call sends a command and waits for its result.
func (c *Client) call(ctx context.Context, msg map[string]any) (json.RawMessage, error) {
	c.mu.Lock()
	conn := c.conn
	if conn == nil {
		c.mu.Unlock()
		return nil, errors.New("hass: not connected")
	}
	c.nextID++
	id := c.nextID
	ch := make(chan result, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	msg["id"] = id
	if err := writeJSON(ctx, conn, msg); err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		if !r.Success {
			if r.Error != nil {
				return nil, fmt.Errorf("hass: %s: %s", r.Error.Code, r.Error.Message)
			}
			return nil, errors.New("hass: command failed")
		}
		return r.Result, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Fire calls a service and returns when the call is on the wire, without
// a wait for the result: Home Assistant handles the messages of one
// WebSocket in order, so keys keep their order, and the next key need not
// wait for a round trip. A failed result is logged.
func (c *Client) Fire(ctx context.Context, domain, service, entity string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	c.mu.Lock()
	conn := c.conn
	if conn == nil {
		c.mu.Unlock()
		return errors.New("hass: not connected")
	}
	c.nextID++
	id := c.nextID
	ch := make(chan result, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	msg := map[string]any{
		"id": id, "type": "call_service", "domain": domain, "service": service,
		"service_data": data, "target": map[string]any{"entity_id": entity},
	}
	if err := writeJSON(ctx, conn, msg); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return err
	}
	go func() {
		select {
		case r := <-ch:
			if !r.Success {
				msg := "command failed"
				if r.Error != nil {
					msg = r.Error.Code + ": " + r.Error.Message
				}
				c.logf("hass: %s.%s %s: %s", domain, service, entity, msg)
			}
		case <-time.After(10 * time.Second):
			c.mu.Lock()
			delete(c.pending, id)
			c.mu.Unlock()
			c.logf("hass: %s.%s %s: no result in 10 s", domain, service, entity)
		}
	}()
	return nil
}

// Service calls a service on an entity, such as media_player.volume_up.
func (c *Client) Service(ctx context.Context, domain, service, entity string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	_, err := c.call(ctx, map[string]any{
		"type": "call_service", "domain": domain, "service": service,
		"service_data": data, "target": map[string]any{"entity_id": entity},
	})
	return err
}

// Scene turns on a scene entity.
func (c *Client) Scene(ctx context.Context, entity string) error {
	return c.Service(ctx, "scene", "turn_on", entity, nil)
}

// The supported_features bits of a cover in Home Assistant.
const (
	coverOpen      = 1
	coverClose     = 2
	coverStop      = 8
	coverOpenTilt  = 16
	coverCloseTilt = 32
	coverStopTilt  = 64
)

// Switch works a control: on or off for a light or a switch, open, close
// or stop for a cover. A cover that only tilts, such as a blind tilt
// motor, gets the tilt service: Home Assistant refuses open_cover on it.
func (c *Client) Switch(ctx context.Context, entity, action string) error {
	domain, _, _ := strings.Cut(entity, ".")
	service := map[string]string{"on": "turn_on", "off": "turn_off", "open": "open_cover", "close": "close_cover", "stop": "stop_cover"}[action]
	if service == "" {
		return fmt.Errorf("no action %q", action)
	}
	if domain == "cover" {
		service = c.coverService(entity, action, service)
	}
	return c.Service(ctx, domain, service, entity, nil)
}

// coverService is the service of a cover for action, from the features
// that the cover reports.
func (c *Client) coverService(entity, action, service string) string {
	e, ok := c.Get(entity)
	if !ok {
		return service
	}
	f, ok := e.Attributes["supported_features"].(float64)
	if !ok {
		return service
	}
	bits := int(f)
	b := map[string][2]int{"open": {coverOpen, coverOpenTilt}, "close": {coverClose, coverCloseTilt}, "stop": {coverStop, coverStopTilt}}[action]
	if bits&b[0] == 0 && bits&b[1] != 0 {
		return service + "_tilt"
	}
	return service
}

// Status is the observed state of a control, such as on, off, open,
// closed, opening or closing. It is empty when Home Assistant does not
// know it or is not connected.
func (c *Client) Status(entity string) string {
	if !c.Online() {
		return ""
	}
	e, ok := c.Get(entity)
	if !ok || e.State == "unavailable" || e.State == "unknown" {
		return ""
	}
	return e.State
}

// Picture fetches a picture of an entity, such as the art of a media
// player, from a path that Home Assistant gives. Only the media player
// proxy paths are allowed.
func (c *Client) Picture(ctx context.Context, path string) (string, []byte, error) {
	if !strings.HasPrefix(path, "/api/media_player_proxy/") {
		return "", nil, errors.New("hass: not a media player picture")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+path, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", nil, fmt.Errorf("hass: picture: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.Header.Get("Content-Type"), b, err
}

func readJSON(ctx context.Context, conn *websocket.Conn, v any) error {
	_, b, err := conn.Read(ctx)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(ctx context.Context, conn *websocket.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, b)
}

// Listed is one entity, for the entities command.
type Listed struct {
	ID      string
	Name    string
	State   string
	Sources []string
}

// List returns the media_player, remote, and scene entities, with the REST
// API. It helps to write the setup file.
func List(ctx context.Context, base, token string) ([]Listed, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/api/states", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("hass: %s", resp.Status)
	}
	var states []struct {
		EntityID string `json:"entity_id"`
		Entity
	}
	if err := json.NewDecoder(resp.Body).Decode(&states); err != nil {
		return nil, err
	}
	var out []Listed
	for _, s := range states {
		domain, _, _ := strings.Cut(s.EntityID, ".")
		switch domain {
		case "media_player", "remote", "scene", "light", "cover", "switch":
		default:
			continue
		}
		l := Listed{ID: s.EntityID, State: s.State}
		l.Name, _ = s.Attributes["friendly_name"].(string)
		if src, ok := s.Attributes["source_list"].([]any); ok {
			for _, v := range src {
				if str, ok := v.(string); ok {
					l.Sources = append(l.Sources, str)
				}
			}
		}
		out = append(out, l)
	}
	return out, nil
}
