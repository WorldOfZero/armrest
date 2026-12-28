// Package roon controls one zone of a Roon Core. The Zone is a Roon
// extension: it connects to the Core at a fixed address, and it does not
// find the Core with SOOD. It subscribes to the zones of the Core, and it
// keeps the state of the zone with the name of the setup file.
//
// The MOO code and the connection code (registration, the token file and
// the ping) are ported from the Roon search provider of TailDash
// (cmd/search-roon, MIT license, same author).
//
// On the first start, enable the extension "Armrest" in Roon, Settings,
// Extensions. The Zone keeps the token of the Core in roon.json in the state
// directory, so the Core does not ask again after a restart.
package roon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/runewake2/armrest/internal/device"
)

// The services of the Roon extension API that the Zone uses.
const (
	svcRegistry  = "com.roonlabs.registry:1"  // node-roon-api lib.js
	svcPing      = "com.roonlabs.ping:1"      // node-roon-api lib.js
	svcTransport = "com.roonlabs.transport:2" // node-roon-api-transport lib.js
	svcImage     = "com.roonlabs.image:1"     // node-roon-api-image lib.js
	svcBrowse    = "com.roonlabs.browse:1"    // node-roon-api-browse lib.js
)

const (
	// ExtensionID is the ID of the extension in Roon. Roon keeps the
	// approval and the token for this ID.
	ExtensionID = "com.github.runewake2.armrest"
	// DisplayName is the name of the extension in Roon, Settings,
	// Extensions.
	DisplayName = "Armrest"
	// callTimeout is the most time of one request to the Core.
	callTimeout = 10 * time.Second
	// pingInterval is the time between two WebSocket pings, as in
	// transport-websocket.js.
	pingInterval = 10 * time.Second
	// maxMessage is the most bytes of one message of the Core. An image is
	// the largest message.
	maxMessage = 4 << 20
	// tokenFile is the file in the state directory with the tokens of the
	// Cores, as the "roonstate" of node-roon-api.
	tokenFile = "roon.json"
)

// Version is the display_version that the extension sends to the Core.
var Version = "dev"

// ErrNotConnected tells that the Zone is not connected to the Core, or
// that the extension waits for approval in Roon.
var ErrNotConnected = errors.New("roon: not connected to the Core, or the extension waits for approval in Roon, Settings, Extensions")

// ErrNoZone tells that the Core has no zone with the name of the setup.
var ErrNoZone = errors.New("roon: the Core has no zone with this name")

// regInfo is the body of com.roonlabs.registry:1/register
// (extension_reginfo of node-roon-api lib.js).
type regInfo struct {
	ExtensionID      string   `json:"extension_id"`
	DisplayName      string   `json:"display_name"`
	DisplayVersion   string   `json:"display_version"`
	Publisher        string   `json:"publisher"`
	Email            string   `json:"email"`
	Website          string   `json:"website,omitempty"`
	RequiredServices []string `json:"required_services"`
	OptionalServices []string `json:"optional_services"`
	ProvidedServices []string `json:"provided_services"`
	Token            string   `json:"token,omitempty"`
}

// coreInfo is the body of the answers of com.roonlabs.registry:1/info and
// /register. Only "Registered" has a token.
type coreInfo struct {
	CoreID         string `json:"core_id"`
	DisplayName    string `json:"display_name"`
	DisplayVersion string `json:"display_version"`
	Token          string `json:"token"`
}

// Zone is one zone of a Roon Core. It implements device.Device,
// device.Mediaer and device.Volumer.
type Zone struct {
	id       string
	addr     string // host:port of the Core
	zoneName string
	// loggedZones is the last list of zone names logged for a missing
	// zone. Under mu.
	loggedZones string
	dir         string // the state directory
	logf        func(format string, args ...any)
	// waitLog is the time after which the Zone logs that the extension
	// waits for approval. Zero is 5 seconds.
	waitLog time.Duration
	// retry is the first wait before a new connection. Zero is 1 second.
	retry time.Duration
	// now gives the time. Tests can replace it.
	now func() time.Time

	// changed is the function of Run. Only the goroutine of Run uses it.
	changed func()

	// bmu keeps one browse at a time: the browse of Roon is a stack of
	// levels for each session key.
	bmu sync.Mutex

	mu      sync.Mutex
	conn    *mooConn // nil until the Core registers the extension
	coreID  string
	waiting bool // the waiting message is logged
	// zones are all the zones of the Core, by zone_id.
	zones map[string]*zone
	// seekAt is the time of the last seek_position of each zone.
	seekAt map[string]time.Time
	state  device.State
	// queue is the queue of the target zone (subscribe_queue).
	queue []queueItem

	// subKey is the last subscription_key, as the subkey counter of
	// moo.js.
	subKey atomic.Int64
}

var (
	_ device.Device  = (*Zone)(nil)
	_ device.Mediaer = (*Zone)(nil)
	_ device.Volumer = (*Zone)(nil)
	_ device.Queuer  = (*Zone)(nil)
)

// New returns the Zone with the id of the setup file. coreAddr is the host
// and port of the Roon Core, for example "192.168.1.20:9330". zoneName is
// the display name of the zone in Roon. stateDir is the directory of the
// token file. logf writes a log line. New does not connect: Run connects.
func New(id, coreAddr, zoneName, stateDir string, logf func(string, ...any)) *Zone {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Zone{id: id, addr: coreAddr, zoneName: zoneName, dir: stateDir, logf: logf, now: time.Now}
}

// ID returns the id of the device in the setup file.
func (z *Zone) ID() string { return z.id }

// State returns the last known state of the zone. It does not block.
func (z *Zone) State() device.State {
	z.mu.Lock()
	defer z.mu.Unlock()
	s := z.state
	if s.Now != nil {
		n := *s.Now
		s.Now = &n
	}
	if s.Volume != nil {
		v := *s.Volume
		s.Volume = &v
	}
	return s
}

// ready returns the connection to the Core, or nil when the Core has not
// registered the extension.
func (z *Zone) ready() *mooConn {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.conn
}

// notify calls the changed function of Run.
func (z *Zone) notify() {
	if z.changed != nil {
		z.changed()
	}
}

// Run connects to the Core and registers, and connects again after an
// error, until ctx ends. It calls changed after each change of the state.
func (z *Zone) Run(ctx context.Context, changed func()) {
	z.changed = changed
	first := z.retry
	if first == 0 {
		first = time.Second
	}
	wait := first
	for ctx.Err() == nil {
		start := time.Now()
		err := z.session(ctx)
		z.disconnected()
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			wait = first
		}
		z.logf("roon: the connection to %s ended: %v. Connecting again in %s", z.addr, err, wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

// disconnected clears the state after the end of a session.
func (z *Zone) disconnected() {
	z.mu.Lock()
	old := z.state
	z.conn = nil
	z.zones = nil
	z.seekAt = nil
	z.state = device.State{}
	z.queue = nil
	z.mu.Unlock()
	if old != (device.State{}) {
		z.notify()
	}
}

// session is one connection to the Core: info, register with the saved
// token, subscribe to the zones, then read the changes until the
// connection ends (ws_connect and ev_registered of node-roon-api lib.js).
func (z *Zone) session(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dctx, dcancel := context.WithTimeout(ctx, callTimeout)
	ws, _, err := websocket.Dial(dctx, "ws://"+z.addr+"/api", nil)
	dcancel()
	if err != nil {
		return err
	}
	ws.SetReadLimit(maxMessage)
	m := newMooConn(ws, z.serve, z.logf)
	errc := make(chan error, 1)
	go func() { errc <- m.readLoop(ctx) }()
	defer m.close()
	go z.ping(ctx, m)

	ictx, icancel := context.WithTimeout(ctx, callTimeout)
	ans, err := m.call(ictx, svcRegistry+"/info", nil)
	icancel()
	if err != nil {
		return fmt.Errorf("info: %w", err)
	}
	var info coreInfo
	if err := result(ans, &info); err != nil {
		return fmt.Errorf("info: %w", err)
	}

	if err := z.register(ctx, m, info, errc); err != nil {
		return err
	}

	key := z.subKey.Add(1)
	sid, sch, err := m.subscribe(ctx, svcTransport+"/subscribe_zones", map[string]any{"subscription_key": key})
	if err != nil {
		return fmt.Errorf("subscribe_zones: %w", err)
	}
	defer m.forget(sid)
	// The queue follows the target zone: a new zone_id (a group that
	// changes) is a new subscription.
	var qZone, qsid string
	var qch <-chan *message
	var qkey int64
	defer func() {
		if qsid != "" {
			m.forget(qsid)
		}
	}()
	for {
		select {
		case err := <-errc:
			return err
		case ans, ok := <-sch:
			if !ok {
				return <-errc
			}
			if err := z.apply(ans); err != nil {
				return fmt.Errorf("subscribe_zones: %w", err)
			}
			z.mu.Lock()
			id := ""
			if t := z.target(); t != nil {
				id = t.ZoneID
			}
			z.mu.Unlock()
			if id == qZone {
				continue
			}
			if qsid != "" {
				m.forget(qsid)
				go m.send(ctx, svcTransport+"/unsubscribe_queue", map[string]any{"subscription_key": qkey})
				qsid, qch = "", nil
			}
			z.setQueue(nil)
			qZone = id
			if id == "" {
				continue
			}
			qkey = z.subKey.Add(1)
			qsid, qch, err = m.subscribe(ctx, svcTransport+"/subscribe_queue", map[string]any{"zone_or_output_id": id, "max_item_count": maxQueue, "subscription_key": qkey})
			if err != nil {
				return fmt.Errorf("subscribe_queue: %w", err)
			}
		case ans, ok := <-qch:
			if !ok {
				qch = nil
				continue
			}
			z.mu.Lock()
			q, changed, err := applyQueue(z.queue, ans)
			z.queue = q
			z.mu.Unlock()
			if err != nil {
				z.logf("roon: queue: %v", err)
			}
			if changed {
				z.notify()
			}
		}
	}
}

// setQueue replaces the queue, and tells Run when it changed.
func (z *Zone) setQueue(q []queueItem) {
	z.mu.Lock()
	was := len(z.queue)
	z.queue = q
	z.mu.Unlock()
	if was > 0 || len(q) > 0 {
		z.notify()
	}
}

// register registers the extension with the token of the Core, and waits
// for the answer "Registered". Then the Zone is online.
func (z *Zone) register(ctx context.Context, m *mooConn, info coreInfo, errc <-chan error) error {
	reg := regInfo{
		ExtensionID:      ExtensionID,
		DisplayName:      DisplayName,
		DisplayVersion:   Version,
		Publisher:        "Armrest",
		Email:            "",
		Website:          "https://github.com/runewake2/armrest",
		RequiredServices: []string{svcTransport, svcImage, svcBrowse},
		OptionalServices: []string{},
		ProvidedServices: []string{svcPing},
		Token:            z.token(info.CoreID),
	}
	if reg.Token == "" {
		z.logf("roon: no saved token for Core %q in %s: Roon asks for approval", info.DisplayName, z.dir)
	}
	_, ch, err := m.send(ctx, svcRegistry+"/register", reg)
	if err != nil {
		return fmt.Errorf("register: %w", err)
	}
	// The register request stays open: the Core can send "Registered"
	// again. m.close closes it when the session ends.
	// The Core answers the register request only when the extension is
	// enabled in Roon. Until then the request stays open.
	wait := z.waitLog
	if wait == 0 {
		wait = 5 * time.Second
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			z.mu.Lock()
			if !z.waiting {
				z.waiting = true
				z.logf("roon: waiting for approval in Roon → Settings → Extensions (%s on Core %q)", DisplayName, info.DisplayName)
			}
			z.mu.Unlock()
		case err := <-errc:
			return err
		case ans, ok := <-ch:
			if !ok {
				return <-errc
			}
			if ans.name != "Registered" {
				z.logf("roon: register: the Core answered %s %s", ans.verb, ans.name)
				if ans.verb == verbComplete {
					return fmt.Errorf("register: the Core answered %s", ans.name)
				}
				continue
			}
			var r coreInfo
			if err := json.Unmarshal(ans.body, &r); err != nil {
				return fmt.Errorf("register: %w", err)
			}
			switch {
			case r.Token == "":
				z.logf("roon: the Core sent no token: Roon will ask for approval after a restart")
			case r.Token != reg.Token && reg.Token != "":
				z.logf("roon: the Core did not take the saved token, and sent a new one")
			}
			if r.Token != "" {
				if err := z.saveToken(r.CoreID, r.Token); err != nil {
					z.logf("roon: save the token: %v", err)
				}
			}
			z.mu.Lock()
			z.conn, z.coreID, z.waiting = m, r.CoreID, false
			z.state = z.compute()
			z.mu.Unlock()
			z.logf("roon: registered with Roon Core %q (%s) at %s", r.DisplayName, r.DisplayVersion, z.addr)
			z.notify()
			return nil
		}
	}
}

// ping sends a WebSocket ping at each pingInterval, and closes m when the
// Core does not answer, as transport-websocket.js does.
func (z *Zone) ping(ctx context.Context, m *mooConn) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.done:
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, pingInterval)
			err := m.ws.Ping(pctx)
			cancel()
			if err != nil {
				z.logf("roon: the Core did not answer a ping: %v", err)
				m.close()
				return
			}
		}
	}
}

// serve answers the requests of the Core. The extension provides only
// com.roonlabs.ping:1 (init_services of node-roon-api lib.js). Another
// request gets InvalidRequest, as register_service answers it.
func (z *Zone) serve(m *mooConn, req *message) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var err error
	switch {
	case req.service == svcPing && req.name == "ping":
		err = m.reply(ctx, req, verbComplete, "Success", nil)
	case req.service == svcPing:
		err = m.reply(ctx, req, verbComplete, "InvalidRequest", map[string]string{"error": "unknown request name (" + req.service + ") : " + req.name})
	default:
		err = m.reply(ctx, req, verbComplete, "InvalidRequest", map[string]string{"error": "unknown service: " + req.service})
	}
	if err != nil {
		z.logf("roon: answer %s/%s: %v", req.service, req.name, err)
	}
}

// tokens is the token file: the token of each Core, by core_id.
type tokens struct {
	Tokens map[string]string `json:"tokens"`
}

func (z *Zone) readTokens() tokens {
	var t tokens
	b, err := os.ReadFile(filepath.Join(z.dir, tokenFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &t); err != nil {
			z.logf("roon: %s: %v", tokenFile, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		z.logf("roon: read the token: %v", err)
	}
	if t.Tokens == nil {
		t.Tokens = map[string]string{}
	}
	return t
}

// token returns the saved token of the Core id, or "".
func (z *Zone) token(id string) string { return z.readTokens().Tokens[id] }

// saveToken saves the token of the Core id, so that the Core knows the
// extension after a restart and does not ask for approval again.
func (z *Zone) saveToken(id, token string) error {
	t := z.readTokens()
	if t.Tokens[id] == token {
		return nil
	}
	t.Tokens[id] = token
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(z.dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(z.dir, tokenFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(z.dir, tokenFile))
}

// do sends a request on the connection to the Core, and reads the JSON
// answer into v. It returns ErrNotConnected at once when the Zone is not
// connected.
func (z *Zone) do(ctx context.Context, name string, body, v any) error {
	m := z.ready()
	if m == nil {
		return ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ans, err := m.call(ctx, name, body)
	if err != nil {
		return err
	}
	return result(ans, v)
}
