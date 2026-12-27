# Armrest

Armrest is a remote control for the media room, used from the couch. It replaces a universal remote (a Sofabaton) that is slow, drops presses, breaks activities, shows no state, and is hard to configure.

A phone, or a cheap Android device that stays on the couch, shows the remote. A Go server on the home network talks to the devices: Home Assistant, Roon, an NVIDIA Shield, an Xbox, the Epson projector, and the Sennheiser AMBEO soundbar. The design is in [[vision]] and [[architecture-options]].

| watch | pad | now | room |
|---|---|---|---|
| ![The activities as large words: shield in the accent color, xbox, music, off](docs/renders/watch.png) | ![The pad: a large touch area with faint chevrons, and back, home, menu, type, and play](docs/renders/pad.png) | ![What plays now: the art, the title, the position, and previous, pause, next](docs/renders/now.png) | ![Scenes as square tiles, and the state of each device](docs/renders/room.png) |

| Starting an activity | Typing on the Shield |
|---|---|
| ![The progress line: projector done, shield turning off, soundbar selecting input xbox, xbox turning on](docs/renders/starting.png) | ![The phone keyboard field above the pad, with the text "the long qu"](docs/renders/type.png) |

The renders come from the demo room. Open Sans stands in for the system font of the phones. `node scripts/render.mjs` makes them again (see the file for how).

## Try it

You need Go 1.26. No devices are needed:

```sh
go build -o bin/armrest ./cmd/armrest
./bin/armrest -demo -listen :8080
```

Open http://localhost:8080 in a phone-sized browser window. The demo room has fake devices that act after 300 ms; the projector warms up in 6 s.

## Run it for the room

```sh
ARMREST_HASS_TOKEN=... ./bin/armrest -config examples/media-room.yaml -state state
./bin/armrest pair -config examples/media-room.yaml shield   # once, with the code on the screen
```

The setup file is described in `internal/config/config.go` and [[activities]]. The deployment on minerva is in [[deploy/README]].

## The code

| Path | What |
|---|---|
| `cmd/armrest` | The server, the demo mode, and `pair` |
| `internal/room` | The state of the room, the command queues, holds, and the activity reconciler |
| `internal/server` | HTTP and the WebSocket of the phones ([[protocol]]) |
| `internal/web` | The web app: one page with the CSS and the script inline ([[ui]]) |
| `internal/hass`, `internal/atvremote`, `internal/roon`, `internal/fake` | The adapters |

`sh scripts/check.sh` runs gofmt, `go vet`, the tests, and `sisyphus lint`.

Issues are in `issues/`, managed with [sisyphus](https://github.com/runewake2/sisyphus). How to work here: [[CONTRIBUTING]], and for agents [[AGENTS]].
