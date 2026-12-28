// Package server serves the web app and the WebSocket of the phones
// ([[protocol]]).
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/room"
	"github.com/runewake2/armrest/internal/search"
	"github.com/runewake2/armrest/internal/web"
)

// stateEvery is the shortest time between two state messages to a phone.
const stateEvery = 50 * time.Millisecond

// LyricsFunc returns the lyrics of a track, as JSON.
type LyricsFunc func(ctx context.Context, track, artist, album string, duration float64) (any, error)

// ArtFunc returns an image for the rest of an art path.
type ArtFunc func(ctx context.Context, rest string) (contentType string, data []byte, err error)

// Server is the HTTP server of Armrest.
type Server struct {
	Room    *room.Room
	App     *web.App
	Version string
	// Art serves /art/<name>/<rest>, by name, such as "roon".
	Art map[string]ArtFunc
	// Lyrics serves /lyrics?track=&artist=&album=&duration=; nil is none.
	Lyrics LyricsFunc
	// Search finds and plays films, shows, music and videos; nil is none.
	Search *search.Engine
	Logf   func(string, ...any)
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, s.App.Page, s.App.PageGz) })
	mux.HandleFunc("GET /lite", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, s.App.Lite, s.App.LiteGz) })
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(s.App.SW)
	})
	for p, b := range s.App.Files {
		ct := "image/svg+xml"
		switch {
		case strings.HasSuffix(p, ".webmanifest"):
			ct = "application/manifest+json"
		case strings.HasSuffix(p, ".png"):
			ct = "image/png"
		case strings.HasSuffix(p, ".woff2"):
			ct = "font/woff2"
		case strings.HasSuffix(p, ".txt"):
			ct = "text/plain; charset=utf-8"
		}
		mux.HandleFunc("GET "+p, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(b)
		})
	}
	mux.HandleFunc("GET /ws", s.ws)
	mux.HandleFunc("GET /art/{name}/{rest...}", s.art)
	mux.HandleFunc("GET /lyrics", s.lyrics)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	return mux
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, page, pageGz []byte) {
	etag := `"` + s.App.Version + `"`
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		w.Write(pageGz)
		return
	}
	w.Write(page)
}

func (s *Server) art(w http.ResponseWriter, r *http.Request) {
	f := s.Art[r.PathValue("name")]
	if f == nil {
		http.NotFound(w, r)
		return
	}
	rest := r.PathValue("rest")
	if q := r.URL.RawQuery; q != "" {
		rest += "?" + q
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	ct, b, err := f(ctx, rest)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Write(b)
}

func (s *Server) lyrics(w http.ResponseWriter, r *http.Request) {
	if s.Lyrics == nil {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	dur, _ := strconv.ParseFloat(q.Get("duration"), 64)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	l, err := s.Lyrics(ctx, q.Get("track"), q.Get("artist"), q.Get("album"), dur)
	if err != nil {
		if s.Logf != nil {
			s.Logf("lyrics: %q: %v", q.Get("track"), err)
		}
		http.Error(w, "no lyrics", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=3600")
	json.NewEncoder(w).Encode(l)
}

// in is a message of a phone.
type in struct {
	T  string `json:"t"`
	N  int    `json:"n"`
	D  string `json:"d"`
	K  string `json:"k"`
	P  string `json:"p"`
	V  string `json:"v"`
	A  string `json:"a"`
	ID string `json:"id"`
	// Pos is the position of a seek, in seconds, or a volume level.
	Pos float64 `json:"pos"`
	// Del and Ins are the change of a text: del characters deleted at
	// the end, then ins added.
	Del int    `json:"del"`
	Ins string `json:"ins"`
}

func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	out := make(chan []byte, 64)
	sendMsg := func(v any) {
		b, _ := json.Marshal(v)
		select {
		case out <- b:
		default: // a slow phone loses replies, never the server
		}
	}
	changes, stop := s.Room.Subscribe()
	defer stop()

	// The writer: replies at once, the state at most every stateEvery.
	go func() {
		defer cancel()
		var last []byte
		writeState := func() error {
			b, _ := json.Marshal(map[string]any{"t": "state", "s": s.Room.State()})
			if bytes.Equal(b, last) {
				return nil
			}
			last = b
			return c.Write(ctx, websocket.MessageText, b)
		}
		// app is the version of the page: a phone that runs an older page
		// from its cache reloads.
		hello, _ := json.Marshal(map[string]any{"t": "hello", "v": s.Version, "app": s.App.Version, "search": s.Search.Sources()})
		if c.Write(ctx, websocket.MessageText, hello) != nil || writeState() != nil {
			return
		}
		var next time.Time
		var timer <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-out:
				if c.Write(ctx, websocket.MessageText, b) != nil {
					return
				}
			case <-changes:
				if wait := time.Until(next); wait > 0 {
					if timer == nil {
						timer = time.After(wait)
					}
					continue
				}
				next = time.Now().Add(stateEvery)
				if writeState() != nil {
					return
				}
			case <-timer:
				timer = nil
				next = time.Now().Add(stateEvery)
				if writeState() != nil {
					return
				}
			}
		}
	}()

	// A new search cancels the search before it: its late groups are of no use.
	var stopSearch context.CancelFunc = func() {}
	defer func() { stopSearch() }()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m in
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if m.T == "ping" {
			sendMsg(map[string]any{"t": "pong"})
			continue
		}
		if m.T == "search" {
			stopSearch()
			sctx, cancelSearch := context.WithCancel(ctx)
			stopSearch = cancelSearch
			n, q := m.N, m.V
			go s.Search.Search(sctx, q, func(g search.Group) {
				if sctx.Err() == nil {
					sendMsg(map[string]any{"t": "found", "n": n, "g": g})
				}
			})
			continue
		}
		n := m.N
		done := func(err error) {
			if err != nil {
				sendMsg(map[string]any{"t": "err", "n": n, "m": err.Error()})
			}
		}
		// The ack goes out before the device acts.
		sendMsg(map[string]any{"t": "ack", "n": n})
		switch m.T {
		case "k":
			s.Room.Key(m.D, device.Key(m.K), m.P, done)
		case "txt":
			s.Room.Text(m.D, m.V, m.Del, m.Ins, done)
		case "vol":
			if m.A == "set" {
				s.Room.SetVolume(int(m.Pos), done)
			} else {
				s.Room.Volume(m.A, done)
			}
		case "media":
			s.Room.Media(device.Media(m.A), done)
		case "act":
			done(s.Room.Start(m.ID))
		case "fix":
			done(s.Room.Fix())
		case "scene":
			s.Room.Scene(m.ID, done)
		case "seek":
			s.Room.Seek(m.Pos, done)
		case "queue":
			s.Room.PlayFrom(m.ID, done)
		case "ctl":
			s.Room.Control(m.ID, done)
		case "app":
			s.Room.Launch(m.D, m.ID, done)
		case "play":
			// Opening the app can take some seconds: the reply comes later.
			go func(id string) {
				pctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				err := s.Search.Play(pctx, id)
				if err != nil && s.Logf != nil {
					s.Logf("search: play %s: %v", id, err)
				}
				done(err)
			}(m.ID)
		default:
			done(errUnknown(m.T))
		}
	}
}

type errUnknown string

func (e errUnknown) Error() string { return "unknown message " + string(e) }
