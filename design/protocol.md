# Protocol

Status: Draft. Issue: [[first-slice]].

The phone and the server talk over one WebSocket at `/ws`. Each message is one JSON object with a type `t`. The messages are short, because a key press must go out at once ([[clients#Instant presses]]).

## Phone to server

Each command has a number `n`, which the phone counts up. The server answers each command with `ack` or `err` and the same `n`, at once, before the device acts.

| `t` | Fields | Does |
|---|---|---|
| `k` | `d` device (empty: the pad device of the activity), `k` key, `p` `tap`, `down`, `hold`, or `up` | A key. `hold` repeats every 250 ms while a key is down. If no `hold` or `up` arrives for 600 ms, the server ends the hold. |
| `txt` | `d`, `v` the whole text of the field | Text into the focused field. |
| `vol` | `a` `up`, `down`, or `mute` | Volume of the volume device of the activity. |
| `media` | `a` `play-pause`, `next`, `previous` | Playback of the now-playing device of the activity. |
| `ctl` | `id` the control | Work the control by its observed state: a light or a switch that is on turns off, else on; a cover that is open or opening closes, else opens. It never changes the activity. |
| `app` | `d` the device, `id` the app | Open the app of the device. When the active activity does not use the device, start the activity that does first. |
| `seek` | `pos`: the position in seconds | Move what plays on the now-playing device of the activity to the position. |
| `act` | `id` | Starts an activity. `off` is an activity. |
| `fix` | | Runs the reconciler again for the active activity. |
| `scene` | `id` | Turns on a scene. |
| `ping` | | The server answers `pong`. The phone sends it a few times each second while it is visible, to keep the Wi-Fi awake. |

## Server to phone

| `t` | Fields | When |
|---|---|---|
| `hello` | `v` server version | On connect. |
| `state` | `s` the whole room state | On connect, and after each change, at most every 50 ms. |
| `ack` | `n` | The server took the command. |
| `err` | `n`, `m` message | The command failed. |
| `pong` | | The answer to `ping`. |

The room state is small (about 2 KB), so the server always sends all of it. The phone needs no merge logic. Its fields are in `internal/room/state.go`.
