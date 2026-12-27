# Vision

Status: Draft

Armrest is the remote control of the media room. A person on the couch picks up a phone, or taps it on the NFC tag of the couch, and the remote is ready in milliseconds. A press acts at once. The remote shows what the devices really do, and a change to its setup is a small text edit.

**Speed is the main goal** ([[0001-hybrid-server]]). When two designs are equal in other ways, choose the faster one.

## The problems to fix

The current remote is a Sofabaton. Each problem below has a rule in Armrest that fixes it.

| Problem | Rule in Armrest |
|---|---|
| Presses lag, get lost, or need a second try | Act on finger down. Keep a connection open to each device, and use the fastest local path. Confirm each press on the phone. See [[#Latency budget]] and [[clients#Instant presses]]. |
| Activities leave devices in the wrong state | An activity states the target state of each device, not a list of presses. The server compares that target with the observed state, and it sends only the changes. See [[activities]]. |
| The remote shows no state | The phone shows the observed state of each device and what plays now. An assumed state (for example, after an IR command) looks different from an observed state. |
| The setup is hard to change | The whole setup is one text file in git, with a schema and a check. A change takes effect without a restart. |

## Who uses it

- Everyone in the home, on their own phone: iPhones and Android phones ([[clients]]).
- A dedicated Android device that stays on the couch, always ready.
- Guests on the local network, with no account and no tailnet ([[design-questions#Q3]]).
- Anyone who taps their phone on the NFC tag of the couch.

## What it controls

The first version controls:

| Area | Devices and services |
|---|---|
| Watch | NVIDIA Shield (Android TV), Xbox, Jellyfin playback on the Shield, the projector power and input |
| Listen | Roon zones, Jellyfin music through Music Assistant |
| Sound | Sennheiser AMBEO Soundbar Max: volume, mute, input |
| Room | Lights and scenes in Home Assistant |

[[devices]] gives the path to each device and what Armrest can observe.

## The main screens

1. **Now**: the active activity, what plays now (art, title, position), play and pause, and volume. This is the first screen.
2. **Pad**: a large touch area for the D-pad (swipe to move, tap to select) and the buttons Back, Home, and Menu. It controls the device of the active activity. A **Type** button opens the phone keyboard, and the text goes to the Shield as the person types ([[clients#Keyboard input]]).
3. **Activities**: Watch Shield, Play Xbox, Listen, Off. One tap. Progress shows for each device.
4. **Browse**: search and play from Roon and Jellyfin.
5. **Room**: scenes and lights.

Volume is on every screen.

## Latency budget

Targets on the home Wi-Fi. They are guesses until [[spike-ha-latency]] measures them.

| Action | Target, press to effect |
|---|---|
| Open the app (icon or NFC tag) to a usable remote | < 100 ms (cache warm) |
| D-pad press, play, pause, volume step | < 100 ms |
| Feedback on the phone that the server got the press | < 30 ms |
| State change shown on the phone after the device changes | < 500 ms |
| Activity complete (from devices off) | as fast as the slowest device; progress shows at once |

A held button (D-pad or volume) repeats until the finger lifts. A press is never lost without a message: the phone shows an error and a retry.

## Not goals for the first version

- Control from outside the home. The remote is served on the LAN.
- Voice control.
- Rooms other than the media room. The design must allow more rooms later (open question [[design-questions#Q7]]).
- A native iOS app.
