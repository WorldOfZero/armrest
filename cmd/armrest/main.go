// Command armrest is the server of Armrest, the remote of the media room.
//
//	armrest -config setup.yaml           serve the room of the setup file
//	armrest -demo                        serve the demo room, with fake devices
//	armrest pair -config setup.yaml ID   pair with an Android TV device
package main

import (
	"bufio"
	"context"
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

	"github.com/runewake2/armrest/internal/atvremote"
	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/demo"
	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
	"github.com/runewake2/armrest/internal/hass"
	"github.com/runewake2/armrest/internal/room"
	"github.com/runewake2/armrest/internal/roon"
	"github.com/runewake2/armrest/internal/server"
	"github.com/runewake2/armrest/internal/web"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "pair" {
		pair(os.Args[2:])
		return
	}
	cfgPath := flag.String("config", "", "the setup file")
	demoMode := flag.Bool("demo", false, "serve the demo room with fake devices")
	listen := flag.String("listen", ":8080", "the address to listen on")
	stateDir := flag.String("state", "state", "the directory for tokens and certificates")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	art := map[string]server.ArtFunc{}
	var r *room.Room
	if *demoMode {
		cfg, devs, _ := demo.Room()
		r = room.New(cfg, devs, demo.Scener{}, log.Printf)
		art["demo"] = demo.Art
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
		devs := map[string]device.Device{}
		for id, d := range cfg.Devices {
			switch d.Adapter {
			case "hass":
				devs[id] = hass.NewDevice(id, d, hc)
			case "atvremote":
				devs[id] = atvremote.New(id, d.Address, filepath.Join(*stateDir, id), log.Printf)
			case "roon":
				z := roon.New(id, d.Address, d.Zone, filepath.Join(*stateDir, id), log.Printf)
				devs[id] = z
				art["roon"] = func(ctx context.Context, key string) (string, []byte, error) { return z.Image(ctx, key, 600, 600) }
			case "fake":
				devs[id] = fake.New(id, d.Kind)
			}
		}
		var sc device.Scener
		if hc != nil {
			sc = hc
		}
		r = room.New(cfg, devs, sc, log.Printf)
	}
	go r.Run(ctx)

	app := web.Build()
	s := &server.Server{Room: r, App: app, Version: version, Art: art, Logf: log.Printf}
	srv := &http.Server{Addr: *listen, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	log.Printf("armrest %s (app %s) on %s", version, app.Version, *listen)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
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
