# Architecture options

Status: Decided (Draft C, [[0001-hybrid-server]]). Issue: [[design-phase]].

There are three ways to build Armrest. Each draft optimizes for one goal. The recommendation is at the end.

```mermaid
flowchart LR
  subgraph A["A: Home Assistant only"]
    pa[Phone] -->|HA WebSocket| ha1[Home Assistant] --> da[Devices]
  end
  subgraph B["B: Direct"]
    pb[Phone] -->|WebSocket| sb[Armrest server] --> db[Devices]
  end
  subgraph C["C: Hybrid"]
    pc[Phone] -->|WebSocket| sc[Armrest server]
    sc --> ha3[Home Assistant] --> dc[Most devices]
    sc --> lib[Roon and Jellyfin libraries]
    sc -.->|only if measured too slow| fast[Direct adapter]
  end
```

## Draft A: Home Assistant only (least to build)

The phone app talks to the Home Assistant WebSocket API. Activities are Home Assistant scripts. There is no Armrest server.

- Home Assistant already has integrations for each device: Android TV Remote (Shield), Xbox, Roon, Jellyfin, the AMBEO soundbar (a community integration), and the lights.
- `subscribe_entities` gives the state of every device as a stream. `call_service` sends commands.
- Each phone needs a Home Assistant token. A token has every right of its user, so a guest phone gets full control of the home.
- Activities as Home Assistant scripts can check state with conditions, but the progress of each device is hard to show on the phone, and the setup is YAML in Home Assistant, not in this repo.
- `remote.send_command` has `hold_secs`, but only as a fixed time. A hold that ends when the finger lifts is not possible. Repeated short presses can replace it.
- Browsing the Roon and Jellyfin libraries through the media browser of Home Assistant is slow and limited. Search is weak.

## Draft B: Direct to each device (fastest, most control)

An Armrest server (Go) keeps its own connection to each device. Home Assistant is used only for lights.

- Shield: the Android TV Remote protocol v2 (TLS, protobuf, pairing with a code). Key down and key up are separate, so a hold works correctly.
- Roon: the Roon extension API (the home already runs a Go Roon extension for Taildash search, which can be reused).
- Jellyfin: the Sessions API and its WebSocket.
- AMBEO: its local HTTP API (undocumented; see [[devices#Sennheiser AMBEO Soundbar Max]]).
- Xbox and TV: IR or CEC hardware, or the cloud API of the Xbox.
- Each protocol is code to write, keep, and fix when a vendor changes it. Home Assistant already does this work and has users who find the bugs.

## Draft C: Hybrid (recommended)

An Armrest server (Go) sits between the phones and the devices. It uses Home Assistant for most control and state. It talks directly to Roon and Jellyfin for the library. A direct adapter replaces the Home Assistant path for one device only when a measurement shows that the Home Assistant path is too slow or cannot do the job.

- Every device is behind one interface in the server: `Observe() state stream`, `Send(command)`, and optional `KeyDown` and `KeyUp`. The Home Assistant adapter is the first one. A direct adapter for the same device can replace it with no change to the phone app.
- The server owns the activities, the setup file, and the reconciler ([[activities]]). The phone gets one compact state stream made for the screens.
- The phones never hold a Home Assistant token. The server has one token, for a Home Assistant user with only the rights it needs. Guests can get a remote with fewer rights.
- The library screens use Roon and Jellyfin directly, because their search and browse are much better than the media browser of Home Assistant.
- The server adds one network hop. On the home network it adds a few milliseconds. [[spike-ha-latency]] measures it.

## Comparison

| | A: HA only | B: Direct | C: Hybrid |
|---|---|---|---|
| Work to build | Smallest | Largest | Medium |
| D-pad latency | HA path (to measure) | Best | HA path, or direct where needed |
| Hold until the finger lifts | No (repeats only) | Yes | Repeats first; yes with a direct adapter |
| Xbox | Cloud API (slow) or IR through HA | IR or cloud, own code | IR through HA |
| Activities that do not break | Hard (HA scripts) | Yes | Yes |
| Progress of each device on the phone | Hard | Yes | Yes |
| Setup in one text file in git | No (HA YAML) | Yes | Yes |
| Library search and browse | Weak | Good | Good |
| Token on each phone | Yes, full rights | No | No |
| Code to keep when vendors change | None | All protocols | Roon and Jellyfin only, at first |
| Works when Home Assistant is down | No | Yes | Library and direct adapters only |

## Recommendation

Draft C. Home Assistant does the device work that it already does well. The Armrest server adds what the Sofabaton lacks: activities by target state, honest state, a setup in git, and fast library screens. Start with Home Assistant for every device. Measure. Add a direct adapter only for a device that fails the [[vision#Latency budget]]. The most likely first one is the Shield, for a hold that ends when the finger lifts.

Accepted on 2026-12-27, with speed as the main goal: [[0001-hybrid-server]]. Because of that goal, the Shield gets a direct adapter from the start.
