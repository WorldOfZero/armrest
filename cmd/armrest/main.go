// Command armrest is the server of Armrest, the remote of the media room.
//
//	armrest -config setup.yaml           serve the room of the setup file
//	armrest -demo                        serve the demo room, with fake devices
//	armrest pair -config setup.yaml ID   pair with an Android TV device
//	armrest entities -url URL            list the Home Assistant entities for the setup file
//
// With -https, the server gets the certificate of its MagicDNS name from a
// Tailscale sidecar (-tailscaled) and serves HTTPS on the tailnet and the LAN.
// The plain -listen address then serves /healthz and sends the rest to HTTPS.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/runewake2/armrest/internal/ambeo"
	"github.com/runewake2/armrest/internal/atvremote"
	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/demo"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
	"github.com/runewake2/armrest/internal/hass"
	"github.com/runewake2/armrest/internal/jellyfin"
	"github.com/runewake2/armrest/internal/lyrics"
	"github.com/runewake2/armrest/internal/room"
	"github.com/runewake2/armrest/internal/roon"
	"github.com/runewake2/armrest/internal/search"
	"github.com/runewake2/armrest/internal/server"
	"github.com/runewake2/armrest/internal/split"
	"github.com/runewake2/armrest/internal/tlscert"
	"github.com/runewake2/armrest/internal/web"
	"github.com/runewake2/armrest/internal/youtube"
)

// version is set at build time: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "pair" {
		pair(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "entities" {
		entities(os.Args[2:])
		return
	}
	cfgPath := flag.String("config", "", "the setup file")
	demoMode := flag.Bool("demo", false, "serve the demo room with fake devices")
	demoArt := flag.String("demo-art", "", "a folder of art for the demo, <name>.jpg (kept out of the repo)")
	listen := flag.String("listen", ":8080", "the address to listen on")
	stateDir := flag.String("state", "state", "the directory for tokens and certificates")
	httpsAddr := flag.String("https", "", "the address for HTTPS with the Tailscale certificate, such as :443")
	tsSocket := flag.String("tailscaled", "/var/run/tailscale/tailscaled.sock", "the LocalAPI socket of tailscaled, for -https")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	art := map[string]server.ArtFunc{}
	var r *room.Room
	var finder *search.Engine
	if *demoMode {
		cfg, devs, fakes := demo.Room()
		r = room.New(cfg, devs, demo.NewScener(), log.Printf)
		demo.ArtDir = *demoArt
		art["demo"] = demo.Art
		var entries []search.Entry
		for _, sr := range cfg.Search {
			entries = append(entries, search.Entry{ID: sr.ID, Label: sr.Label, Src: demo.Source(sr.ID, fakes[sr.Device]), Open: r.Opener(sr)})
		}
		finder = search.New(entries...)
	} else {
		if *cfgPath == "" {
			log.Fatal("give -config, or -demo")
		}
		cfg, err := config.Load(*cfgPath)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.MkdirAll(*stateDir, 0o700); err != nil {
			log.Fatal(err)
		}
		var hc *hass.Client
		if cfg.Hass != nil {
			hc = hass.NewClient(cfg.Hass.URL, os.Getenv(cfg.Hass.TokenEnv), log.Printf)
			go hc.Run(ctx)
			art["hass"] = func(ctx context.Context, rest string) (string, []byte, error) {
				p := strings.TrimPrefix(rest, "?p=")
				p, _ = urlUnescape(p)
				return hc.Picture(ctx, p)
			}
		}
		var yt *youtube.Finder
		if cfg.YouTube != nil {
			if key := os.Getenv(cfg.YouTube.KeyEnv); key != "" {
				yt = youtube.New(key, log.Printf)
			} else {
				log.Printf("youtube: no key in $%s: no thumbnails for YouTube", cfg.YouTube.KeyEnv)
			}
		}
		var jf *jellyfin.Watcher
		jfFor := func(id string) *jellyfin.Watcher {
			if cfg.Jellyfin != nil && cfg.Jellyfin.Device == id {
				return jf
			}
			return nil
		}
		if j := cfg.Jellyfin; j != nil {
			if key := os.Getenv(j.KeyEnv); key != "" {
				jf = jellyfin.New(j.URL, key, j.Match, log.Printf)
				go jf.Run(ctx)
				art["jellyfin"] = jf.Image
			} else {
				log.Printf("jellyfin: no key in $%s: no Jellyfin playback", j.KeyEnv)
			}
		}
		devs := map[string]device.Device{}
		for id, d := range cfg.Devices {
			switch d.Adapter {
			case "hass":
				hd := hass.NewDevice(id, d, hc)
				hd.SetYouTube(yt)
				hd.SetJellyfin(jfFor(id))
				devs[id] = hd
			case "atvremote":
				sh := atvremote.New(id, d.Address, filepath.Join(*stateDir, id), log.Printf)
				devs[id] = sh
				if d.NowPlayer != "" && hc != nil {
					// Keys on the LAN; what plays now from Home Assistant.
					now := hass.NewDevice(id, config.Device{Kind: d.Kind, MediaPlayer: d.NowPlayer, NowPlayer: d.NowPlayer}, hc)
					now.SetYouTube(yt)
					now.SetJellyfin(jfFor(id))
					devs[id] = split.New(sh, now)
				} else if jfFor(id) != nil {
					log.Printf("jellyfin: %s needs now_player and hass: no Jellyfin playback", id)
				}
			case "roon":
				z := roon.New(id, d.Address, d.Zone, filepath.Join(*stateDir, id), log.Printf)
				devs[id] = z
				art["roon"] = func(ctx context.Context, key string) (string, []byte, error) { return z.Image(ctx, key, 600, 600) }
			case "ambeo":
				devs[id] = ambeo.New(id, d.Address, d.Inputs, log.Printf)
			case "fake":
				devs[id] = fake.New(id, d.Kind)
			}
		}
		var sc device.Scener
		if hc != nil {
			sc = hc
		}
		r = room.New(cfg, devs, sc, log.Printf)
		finder = searchEngine(cfg, r, devs, jf, yt)
	}
	go r.Run(ctx)

	app := web.Build()
	s := &server.Server{Room: r, App: app, Version: version, Art: art, Logf: log.Printf, Search: finder}
	// Lyrics come from LRCLIB; the demo has its own, offline.
	if *demoMode {
		s.Lyrics = func(ctx context.Context, track, artist, album string, duration float64) (any, error) {
			return demo.Lyrics(track), nil
		}
	} else {
		lf := lyrics.New()
		s.Lyrics = func(ctx context.Context, track, artist, album string, duration float64) (any, error) {
			return lf.Get(ctx, track, artist, album, duration)
		}
	}
	handler := s.Handler()
	var servers []*http.Server
	plain := handler
	if *httpsAddr != "" {
		certs := tlscert.New(*tsSocket)
		// Wait for the sidecar: the certificate can take some seconds at the first start.
		for {
			lctx, cancel := context.WithTimeout(ctx, time.Minute)
			err := certs.Load(lctx)
			cancel()
			if err == nil || ctx.Err() != nil {
				break
			}
			log.Printf("waiting for the certificate: %v", err)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
		}
		go certs.Keep(ctx, log.Printf)
		domain, _ := certs.Domain(ctx)
		servers = append(servers, &http.Server{Addr: *httpsAddr, Handler: handler, ReadHeaderTimeout: 10 * time.Second,
			TLSConfig: &tls.Config{GetCertificate: certs.GetCertificate, MinVersion: tls.VersionTLS12}})
		plain = toHTTPS(handler, domain)
		log.Printf("https on %s as %s", *httpsAddr, domain)
	}
	servers = append(servers, &http.Server{Addr: *listen, Handler: plain, ReadHeaderTimeout: 10 * time.Second})
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		for _, srv := range servers {
			srv.Shutdown(sctx)
		}
	}()
	log.Printf("armrest %s (app %s) on %s", version, app.Version, *listen)
	errc := make(chan error, len(servers))
	for _, srv := range servers {
		go func() {
			if srv.TLSConfig != nil {
				errc <- srv.ListenAndServeTLS("", "")
			} else {
				errc <- srv.ListenAndServe()
			}
		}()
	}
	if err := <-errc; err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// toHTTPS serves /healthz, and sends every other request to the HTTPS
// address of the domain, so a typed http:// address still works.
func toHTTPS(h http.Handler, domain string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			h.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, "https://"+domain+r.URL.RequestURI(), http.StatusMovedPermanently)
	})
}

// entities lists the media players, remotes, and scenes of Home Assistant,
// with the sources of each media player, to help write the setup file.
func entities(args []string) {
	fs := flag.NewFlagSet("entities", flag.ExitOnError)
	base := fs.String("url", "", "the URL of Home Assistant, such as https://homeassistant.example.ts.net")
	tokenEnv := fs.String("token-env", "ARMREST_HASS_TOKEN", "the environment variable with the token")
	fs.Parse(args)
	if *base == "" {
		log.Fatal("usage: armrest entities -url <Home Assistant URL>   (the token is in $ARMREST_HASS_TOKEN)")
	}
	cfg := &config.Config{Hass: &config.Hass{URL: *base, TokenEnv: *tokenEnv}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	list, err := hass.List(ctx, cfg.Hass.URL, os.Getenv(cfg.Hass.TokenEnv))
	if err != nil {
		log.Fatal(err)
	}
	for _, e := range list {
		line := fmt.Sprintf("%s\t%s\t%s", e.ID, e.State, e.Name)
		if len(e.Sources) > 0 {
			line += "\tsources: " + strings.Join(e.Sources, ", ")
		}
		fmt.Println(line)
	}
}

// pair pairs with an atvremote device of the setup file. The device shows
// a code on the screen, and the person types it here.
func pair(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	cfgPath := fs.String("config", "", "the setup file")
	stateDir := fs.String("state", "state", "the directory for tokens and certificates")
	fs.Parse(args)
	if fs.NArg() != 1 || *cfgPath == "" {
		log.Fatal("usage: armrest pair -config setup.yaml <device id>")
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	id := fs.Arg(0)
	d, ok := cfg.Devices[id]
	if !ok || d.Adapter != "atvremote" {
		log.Fatalf("%s is not an atvremote device", id)
	}
	host := d.Address
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	dir := filepath.Join(*stateDir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	err = atvremote.Pair(context.Background(), host, dir, func(ctx context.Context) (string, error) {
		fmt.Print("the code on the screen: ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		return strings.TrimSpace(line), err
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("paired")
}

func urlUnescape(s string) (string, error) { return url.QueryUnescape(s) }

// searchEngine makes the sources of search of the setup. A source that
// cannot work (no key, or no device of its kind) shows why on the page.
func searchEngine(cfg *config.Config, r *room.Room, devs map[string]device.Device, jf *jellyfin.Watcher, yt *youtube.Finder) *search.Engine {
	var entries []search.Entry
	for _, sr := range cfg.Search {
		en := search.Entry{ID: sr.ID, Label: sr.Label, Open: r.Opener(sr)}
		switch sr.Source {
		case "jellyfin":
			if jf != nil {
				en.Src = jf
			} else {
				en.Off = "no key"
			}
		case "youtube":
			// A search costs 100 of 10,000 units a day: only longer words.
			en.MinLen = 3
			if yt != nil {
				en.Src = yt
			} else {
				en.Off = "no key"
			}
		case "roon":
			if z, ok := devs[sr.Device].(*roon.Zone); ok {
				en.Src = z
			} else {
				en.Off = "no roon device"
			}
		default:
			en.Off = "not here"
		}
		entries = append(entries, en)
	}
	if len(entries) == 0 {
		return nil
	}
	e := search.New(entries...)
	e.Logf = log.Printf
	return e
}
