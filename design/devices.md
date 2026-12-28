# Devices

Status: Draft. Issue: [[design-phase]].

The path to each device, what Armrest can observe, and what is not known yet. "Observed" means that the device reports the state. "Assumed" means that Armrest only knows what it sent. Facts marked *to verify* come from community sources and need a test on the real device.

Speed is the goal ([[0001-hybrid-server]]). The fast path is the D-pad, volume, play and pause, and text input. A device on the fast path gets the fastest local path that exists. Armrest uses IR only when no other path exists, because IR needs line of sight and other light can disturb it ([[0002-avoid-ir]]).

## The room

- The Shield and the Xbox connect to HDMI inputs of the AMBEO Soundbar Max. The soundbar sends the picture to the projector, and the projector sends nothing back: the soundbar is the audio and the switch.
- The projector is an Epson EH-QS100B (4K laser). It turns on through HDMI-CEC over the eARC link when the soundbar or a source turns on.
- So the input of an activity is an input of the soundbar. The projector stays on its one HDMI input.

```mermaid
flowchart LR
  shield[NVIDIA Shield] -->|HDMI| sb[AMBEO Soundbar Max]
  xbox[Xbox] -->|HDMI| sb
  bridge[Room bridge, ESP32] -.->|HDMI-CEC, free input| sb
  sb <-->|HDMI eARC, CEC| pj[Epson EH-QS100B]
  bridge -.->|Bluetooth LE| shield
```

| Device | Fast path (keys, volume) | Observed state | Risk |
|---|---|---|---|
| NVIDIA Shield | Direct: Android TV Remote v2, or Bluetooth LE through the bridge | Power, current app | Choose in [[spike-shield-input]] |
| Xbox | HDMI-CEC through the bridge; the cloud through HA as the fallback | Power, current game (cloud, slow) | CEC keys to verify: [[spike-xbox-control]] |
| Projector (Epson EH-QS100B) | Turns on by CEC over eARC; ESC/VP21 or PJLink on the LAN for state | Power, warm-up, errors | Low: [[spike-projector-control]] |
| AMBEO Soundbar Max | HA community integration, or direct to its local API | Volume, mute, input | Undocumented API: [[spike-ha-latency]] |
| Roon | Direct, Roon extension API | Zones, now playing, queue, volume | Low |
| Jellyfin | Direct, Sessions API | Sessions, now playing | Low |
| Lights and scenes | HA | Yes | Low |

## NVIDIA Shield

The Shield has three possible fast paths. All of them give a true hold (separate key down and key up) and text input.

### Android TV Remote protocol v2 (direct, over the network)

- The protocol of the Google TV phone app: TLS on port 6466, protobuf messages, and pairing once with a code on the screen (port 6467). Home Assistant's [Android TV Remote](https://www.home-assistant.io/integrations/androidtv_remote/) integration uses it through the Python library `androidtvremote2`.
- The Armrest server keeps one connection open, so a key costs one small TLS write. Expected time: a few milliseconds on wired Ethernet. *To measure.*
- Key events have a direction (short, start of a long press, end of a long press), so a hold ends when the finger lifts.
- Text: the protocol has IME messages that the Google TV app uses for its keyboard. They edit the text field that has focus on the Shield. A phone keyboard can type into the search field of the Shield as fast as the person types. *To verify* which apps accept it.
- Only one adapter must own the connection. If Home Assistant also connects, both work, because the Shield accepts several remotes. *To verify.*

### Bluetooth LE keyboard (through the room bridge)

- The bridge ([[#The room bridge]]) pairs with the Shield as a Bluetooth LE keyboard and media remote (HID over GATT). The server sends key down and key up to the bridge on the LAN, and the bridge sends them over Bluetooth.
- A Bluetooth keyboard can type into any text field, in every app. Media keys (play, pause, volume) work too.
- A Bluetooth press can wake the Shield from sleep. *To verify* with a BLE keyboard.
- The extra hop to the bridge costs about one Wi-Fi round trip, and Bluetooth adds the connection interval (7.5 to 30 ms).

### The phone as a Bluetooth keyboard (later)

- A native Android app can act as a Bluetooth HID keyboard (`BluetoothHidDevice`, Android 9 and later). Then the press goes from the phone to the Shield with no server in between.
- Each phone must pair with the Shield. It does not work on iPhones, and a web page cannot do it (Web Bluetooth can only be a client). So it is an option for the couch device only.

[[spike-shield-input]] measures the first two paths and chooses. The proposal: Android TV Remote v2 as the main path, because it needs no hardware and gives the current app; Bluetooth LE through the bridge for wake and as a fallback.

## Xbox

The Xbox is the hardest device. It has no fast local network API.

- Cloud: the Home Assistant [Xbox](https://www.home-assistant.io/integrations/xbox/) integration uses the cloud Xbox Web API. It gives power, the current game or app, and `remote.send_command` with controller buttons. Older community reports give delays of seconds. It is good for state and power on, but not for the D-pad.
- Local power on: the Xbox answers a wake packet on the LAN (UDP) when "Remote features" and instant-on are on. *To verify.*
- HDMI-CEC: the Xbox Series X and S accept navigation and media keys from a TV remote over CEC (Settings, Devices and connections, Remote features, TV and A/V power options: HDMI-CEC and "Use TV remote for console"; the path differs between Xbox versions). The bridge, on a free HDMI input of the soundbar, can send CEC key presses (User Control Pressed and Released) to the logical address of the Xbox. This is local, needs no line of sight, and gives a true hold. *To verify* that the soundbar passes the keys on, and how fast. A CEC message takes about 30 to 50 ms on the bus.
- IR: the Xbox Series X and S take IR from the Xbox Media Remote. It is the last fallback only ([[0002-avoid-ir]]).
- Bluetooth: the Xbox Series consoles have no Bluetooth for accessories. Not a path.
- Most games need a controller anyway. The remote needs the Xbox mostly for power, the dashboard, and media apps.

Proposed: CEC through the bridge for keys and power, the cloud for the current game and as the fallback for keys.

## Projector

Epson EH-QS100B, a 4K laser projector. [User's guide](https://download3.ebz.epson.net/dsc/f/03/00/16/76/85/4bf96af0a9e72071cbc5acfa4c5f16f1da283f9d/UsersGuide_EHQS100B_EN_Rev01.pdf).

- **Power on** comes from HDMI-CEC over the eARC link, when the soundbar or a source turns on. Armrest does not need to send it, but it can, as a fix when CEC fails.
- **State** comes from the LAN. The projector supports Epson's [ESC/VP21](https://files.support.epson.com/docid/cpd6/cpd65864/EN/Monitoring/Reference/esc_vp21_command_list.html) commands over the network (ESC/VP.net, TCP), and PJLink Class 2 with a password. Both give power (including warm-up and cool-down), the input, and errors. Network control must be turned on in the Projector Control menu of the projector.
- Home Assistant has an Epson integration, and a community integration for ESC/VP21 over TCP exists ([ha-epson-projector-link](https://github.com/amosyuen/ha-epson-projector-link)). The projector is not on the fast path, so Home Assistant is a good first adapter. A direct ESC/VP.net adapter is small if it is needed.
- A warm-up takes some seconds. The activity shows it ("projector warming up") from the observed state.
- The input stays the same, because the soundbar switches the sources ([[#The room]]).

## Sennheiser AMBEO Soundbar Max

- Home Assistant: the community integration [ha-ambeo_soundbar](https://github.com/faizpuru/ha-ambeo_soundbar), built on [pyambeo](https://pypi.org/project/pyambeo/). It is local, with a `media_player` for volume, mute, and input.
- The Max uses a different API from the Plus and the Mini. Its native volume is two times the value on its display. A [fix](https://github.com/faizpuru/ha-ambeo_soundbar/pull/108) converts the values. *To verify* that the installed version has it.
- The API is undocumented. A firmware update can break it.
- Volume is on the fast path. If Home Assistant adds a noticeable delay, the server talks to the local HTTP API of the soundbar directly, with the paths that pyambeo uses. [[spike-ha-latency]] decides.
- The soundbar is also the switch of the sources ([[#The room]]). An activity sets its input (for example, the HDMI input of the Shield). Its input must be observed, not assumed.
- The bridge on the CEC bus is a fallback for volume and input.

## Roon

- Direct: the Roon extension API (a WebSocket to the Core). It gives zones, what plays now, the queue, volume, and browse and search of the library.
- The home already runs a Go Roon extension (the Roon search provider of Taildash). Its client code can be reused or shared.
- The extension must be approved once in Roon, Settings, Extensions.
- The Roon Core is on a macvlan address. A container on the normal Docker networks of the same host cannot reach a macvlan address, so the Armrest server must also be on the macvlan network, as the Taildash Roon provider is.


### Queue and lyrics

- The queue comes from `com.roonlabs.transport:2/subscribe_queue` for the target zone (50 items), and a tap calls `play_from_here`. A queue item has the track, the artist, the cover and the length; it does not tell who added it.
- Roon shows lyrics in its own apps, but the extension API does not give them. Armrest gets lyrics from LRCLIB (lrclib.net): an open database with the time of each line, and no key. The server asks for the track, the first artist, the album and the duration, and keeps the answer. The phone asks only when the lyrics view is open, so only those tracks go to LRCLIB.

## Jellyfin

- Direct: the Jellyfin REST API and its WebSocket. `/Sessions` lists the clients that play, with what plays now. The remote control commands of a session (play, pause, seek, stop, next) control the Jellyfin app on the Shield.
- Browse and search use the library API, as Movie Night does. A search result can start playback on the Shield, so a person does not type on the Shield at all.
- Jellyfin music in the home plays through Music Assistant. Armrest can control those players through Home Assistant, if Music Assistant is in Home Assistant. *To verify.*

## Lights and scenes

Home Assistant `scene.turn_on`, `light.turn_on` with brightness, from a list of entities in the setup file.

## The room bridge

An ESP32 board in the media room (approved in [[design-questions#Q10]]). It has Bluetooth LE and an HDMI-CEC connection to a free HDMI input of the soundbar. It connects to the server over the LAN (a WebSocket, or the ESPHome native API), and it keeps that connection open. An IR LED is optional and is used only where nothing else works ([[0002-avoid-ir]]).

| Job | For |
|---|---|
| Bluetooth LE keyboard and media remote | Shield: keys, text, wake (if [[spike-shield-input]] chooses it) |
| HDMI-CEC | Xbox keys and power; a fallback for projector power and soundbar volume and input |
| IR (optional) | The last fallback for the Xbox |

- The CEC wire is one pin of the HDMI connector, so the board needs an HDMI plug or breakout and a simple level circuit. ESPHome has a community CEC component. *To verify* which one works with the soundbar.
- One board can be a Bluetooth keyboard for one host at a time. *To verify* if a second Bluetooth identity on the same board is possible.
- The board uses the free HDMI input of the soundbar ([[design-questions#Q12]]). Another option is an inline tap on the cable of the Xbox, which passes every other pin through. Both put the board on the same CEC wire.

### Protect eARC and CEC

The bridge touches only the CEC pin and ground. eARC audio uses other pins on the output port, so the bridge cannot change the audio. The risk is the CEC wire, which the projector needs to turn on ([[design-questions#Q12]]):

- The bridge connects the CEC pin through an open-drain circuit, as the HDMI standard asks. It never drives the wire high.
- A watchdog in the firmware releases the wire if it stays low for longer than one CEC message, and on a crash or a restart.
- The bridge does not assert hot plug or the 5 V pin, so the soundbar does not see a new source and does not switch to the empty input. *To verify:* the soundbar may want a source there to give the input a CEC address; then the bridge uses a fixed physical address.
- The bridge sends only key presses to the Xbox address and power messages. It never claims to be the TV or the audio system.
- One cable pull removes the bridge, and the room works as before.
- If the spike shows any effect on eARC or on the CEC power-on, the bridge stays off the HDMI bus. Then the Xbox uses the cloud for keys, and IR is the fallback ([[0002-avoid-ir]]).
