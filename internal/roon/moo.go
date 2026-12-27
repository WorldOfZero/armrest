// The MOO code in this file is ported from the Roon search provider of
// TailDash (cmd/search-roon/moo.go, MIT license, same author). The change:
// a subscription has a large buffer, and the connection closes when the
// buffer of a subscription is full, so that no change is lost silently.

package roon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/coder/websocket"
)

// MOO is the protocol of the Roon extension API over a WebSocket. Each
// WebSocket message is one MOO message (node-roon-api, moo.js and
// moomsg.js):
//
//	MOO/1 REQUEST com.roonlabs.registry:1/info
//	Request-Id: 0
//	Content-Length: 2
//	Content-Type: application/json
//
//	{}
//
// The verb is REQUEST, CONTINUE or COMPLETE. A REQUEST names
// "<service>/<name>". A CONTINUE or a COMPLETE answers the REQUEST with the
// same Request-Id, and names the result, for example "Success". A request
// gets zero or more CONTINUE answers and one COMPLETE answer. Both sides send
// requests: the Core sends com.roonlabs.ping:1/ping to the extension.

// The verbs of MOO.
const (
	verbRequest  = "REQUEST"
	verbContinue = "CONTINUE"
	verbComplete = "COMPLETE"
)

// message is one MOO message.
type message struct {
	verb string
	// service and name are of a REQUEST: "com.roonlabs.ping:1" and
	// "ping". For CONTINUE and COMPLETE, name is the result, for example
	// "Success", and service is "".
	service, name string
	requestID     string
	contentType   string
	body          []byte
}

var (
	firstLineRE = regexp.MustCompile(`^MOO/([0-9]+) ([A-Z]+) (.*)$`)
	requestRE   = regexp.MustCompile(`^([^/]+)/(.*)$`)
	headerRE    = regexp.MustCompile(`^([^:]+): *(.*)$`)
)

// parseMessage parses one MOO message with the rules of Moo.prototype.parse
// of moo.js: a Request-Id is required; Content-Type and Content-Length come
// together; with no Content-Length, nothing follows the blank line.
func parseMessage(b []byte) (*message, error) {
	head, body, ok := bytes.Cut(b, []byte("\n\n"))
	if !ok {
		// A message with no headers and no body ends with the blank line
		// after the first line only when it has headers, so this is not
		// valid.
		return nil, errors.New("moo: no blank line after the headers")
	}
	lines := strings.Split(string(head), "\n")
	m := firstLineRE.FindStringSubmatch(lines[0])
	if m == nil {
		return nil, fmt.Errorf("moo: bad first line %q", lines[0])
	}
	msg := &message{verb: m[2]}
	switch msg.verb {
	case verbRequest:
		r := requestRE.FindStringSubmatch(m[3])
		if r == nil {
			return nil, fmt.Errorf("moo: bad request name %q", m[3])
		}
		msg.service, msg.name = r[1], r[2]
	case verbContinue, verbComplete:
		msg.name = m[3]
	default:
		return nil, fmt.Errorf("moo: unknown verb %q", msg.verb)
	}
	length := -1
	hasID := false
	for _, line := range lines[1:] {
		h := headerRE.FindStringSubmatch(line)
		if h == nil {
			return nil, fmt.Errorf("moo: bad header line %q", line)
		}
		switch h[1] {
		case "Request-Id":
			msg.requestID, hasID = h[2], true
		case "Content-Type":
			msg.contentType = h[2]
		case "Content-Length":
			n, err := strconv.Atoi(h[2])
			if err != nil || n < 0 {
				return nil, fmt.Errorf("moo: bad Content-Length %q", h[2])
			}
			length = n
		}
	}
	if !hasID {
		return nil, errors.New("moo: no Request-Id")
	}
	switch {
	case length < 0 && msg.contentType != "":
		return nil, errors.New("moo: Content-Type with no Content-Length")
	case length < 0 && len(body) > 0:
		return nil, errors.New("moo: data after the headers with no Content-Length")
	case length > 0 && msg.contentType == "":
		return nil, errors.New("moo: Content-Length with no Content-Type")
	case length > len(body):
		return nil, errors.New("moo: the body is shorter than Content-Length")
	case length > 0:
		msg.body = body[:length]
	}
	return msg, nil
}

// encodeMessage makes one MOO message. The body is JSON when v is not nil,
// as in send_request, send_continue and send_complete.
func encodeMessage(verb, name, requestID string, v any) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "MOO/1 %s %s\nRequest-Id: %s\n", verb, name, requestID)
	if v == nil {
		b.WriteString("\n")
		return b.Bytes(), nil
	}
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&b, "Content-Length: %d\nContent-Type: application/json\n\n", len(body))
	b.Write(body)
	return b.Bytes(), nil
}

// errClosed tells that the connection to the Core closed before the answer.
var errClosed = errors.New("roon: the connection to the Core closed")

// mooConn is one MOO connection to a Roon Core.
type mooConn struct {
	ws *websocket.Conn
	// serve answers a REQUEST of the Core. It runs on the read loop.
	serve func(c *mooConn, req *message)

	wmu sync.Mutex // one write at a time

	mu      sync.Mutex
	next    int
	pending map[string]chan *message
	// subs are the request ids of the subscriptions.
	subs   map[string]bool
	closed bool
	done   chan struct{}
	logf   func(format string, args ...any)
}

func newMooConn(ws *websocket.Conn, serve func(*mooConn, *message), logf func(string, ...any)) *mooConn {
	return &mooConn{ws: ws, serve: serve, pending: map[string]chan *message{}, subs: map[string]bool{}, done: make(chan struct{}), logf: logf}
}

func (c *mooConn) write(ctx context.Context, b []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	// node-roon-api sends each message as a binary frame
	// (transport-websocket.js).
	return c.ws.Write(ctx, websocket.MessageBinary, b)
}

// send sends a REQUEST, and returns the channel of its answers. The channel
// closes after the COMPLETE answer, or when the connection closes.
func (c *mooConn) send(ctx context.Context, name string, body any) (string, <-chan *message, error) {
	return c.open(ctx, name, body, false)
}

// subscribe sends a REQUEST that starts a subscription, such as
// subscribe_zones. The channel has a large buffer. If the buffer becomes
// full, the connection closes.
func (c *mooConn) subscribe(ctx context.Context, name string, body any) (string, <-chan *message, error) {
	return c.open(ctx, name, body, true)
}

// subBuffer is the number of answers that a subscription keeps before they
// are read.
const subBuffer = 256

func (c *mooConn) open(ctx context.Context, name string, body any, sub bool) (string, <-chan *message, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return "", nil, errClosed
	}
	id := strconv.Itoa(c.next)
	c.next++
	size := 8
	if sub {
		size = subBuffer
		c.subs[id] = true
	}
	ch := make(chan *message, size)
	c.pending[id] = ch
	c.mu.Unlock()
	b, err := encodeMessage(verbRequest, name, id, body)
	if err == nil {
		err = c.write(ctx, b)
	}
	if err != nil {
		c.forget(id)
		return "", nil, err
	}
	return id, ch, nil
}

// forget drops the request id: a late answer to it is ignored.
func (c *mooConn) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch, ok := c.pending[id]; ok {
		delete(c.pending, id)
		delete(c.subs, id)
		close(ch)
	}
}

// call sends a REQUEST and returns its first answer.
func (c *mooConn) call(ctx context.Context, name string, body any) (*message, error) {
	id, ch, err := c.send(ctx, name, body)
	if err != nil {
		return nil, err
	}
	defer c.forget(id)
	select {
	case m, ok := <-ch:
		if !ok {
			return nil, errClosed
		}
		return m, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// reply answers a REQUEST of the Core.
func (c *mooConn) reply(ctx context.Context, req *message, verb, name string, body any) error {
	b, err := encodeMessage(verb, name, req.requestID, body)
	if err != nil {
		return err
	}
	return c.write(ctx, b)
}

// readLoop reads the messages until the connection fails, then closes c.
func (c *mooConn) readLoop(ctx context.Context) error {
	defer c.close()
	for {
		_, b, err := c.ws.Read(ctx)
		if err != nil {
			return err
		}
		m, err := parseMessage(b)
		if err != nil {
			// moo.js closes the connection on a message that it cannot
			// parse.
			return err
		}
		if m.verb == verbRequest {
			c.serve(c, m)
			continue
		}
		if err := c.deliver(m); err != nil {
			return err
		}
	}
}

// deliver gives an answer to its open request. The lock keeps forget from
// closing the channel at the same time.
// deliver returns an error when the buffer of a subscription is full.
func (c *mooConn) deliver(m *message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.pending[m.requestID]
	if !ok {
		// An answer to a request that timed out.
		c.logf("roon: an answer %s %s to request %s that is not open", m.verb, m.name, m.requestID)
		return nil
	}
	select {
	case ch <- m:
	default:
		if c.subs[m.requestID] {
			return fmt.Errorf("roon: the buffer of subscription %s is full", m.requestID)
		}
		c.logf("roon: dropped the answer %s %s to request %s", m.verb, m.name, m.requestID)
	}
	if m.verb == verbComplete {
		delete(c.pending, m.requestID)
		delete(c.subs, m.requestID)
		close(ch)
	}
	return nil
}

// close closes the connection and each open request.
func (c *mooConn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	for id, ch := range c.pending {
		delete(c.pending, id)
		delete(c.subs, id)
		close(ch)
	}
	c.ws.CloseNow()
	close(c.done)
}

// result is the result of an answer: an error for an answer that is not
// "Success" (the callbacks of node-roon-api-transport and -browse), else
// the JSON body in v.
func result(m *message, v any) error {
	if m.name != "Success" {
		var e struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if m.contentType == "application/json" {
			json.Unmarshal(m.body, &e)
		}
		if e.Error == "" {
			e.Error = e.Message
		}
		if e.Error != "" {
			return fmt.Errorf("roon: %s: %s", m.name, e.Error)
		}
		return fmt.Errorf("roon: %s", m.name)
	}
	if v == nil || len(m.body) == 0 {
		return nil
	}
	if m.contentType != "application/json" {
		return fmt.Errorf("roon: the answer is %q, not JSON", m.contentType)
	}
	return json.Unmarshal(m.body, v)
}
