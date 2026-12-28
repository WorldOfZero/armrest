# Clients

Status: Draft. Issue: [[design-phase]].

The home has iPhones, Android phones, and possibly a dedicated couch device. Guests on the LAN use their own phones with no account. An NFC tag on the couch opens the remote. One client must work on all of them: a web app that loads from a cache, and that acts on a press at once.

## Speed targets

Guesses until [[spike-ha-latency]] and the first slice measure them.

| Moment | Target |
|---|---|
| Tap the icon (or the NFC tag) to the first drawn screen, cache warm | < 50 ms |
| To the first press that the app can send | < 100 ms |
| WebSocket open | < 150 ms |
| First visit ever, on the LAN | < 500 ms |
| Finger down to the visual reaction of the button | Same frame (< 16 ms) |
| Finger down to the message on the network | < 5 ms |

## Boot in milliseconds

- **One small file.** The HTML, CSS, and script of the app are one file, less than 30 KB compressed. No web fonts: system fonts. Icons are inline SVG. No framework runtime that is large; Svelte compiles to small code, or the app is plain TypeScript. A size budget in the build fails when the file is too large.
- **Cache first.** A service worker serves the app from its cache and never waits for the network. A new version loads in the background and takes effect on the next open.
- **Last state at once.** The app draws the last known state from local storage in the first frame. It marks that state as old (faded) until the server confirms it. It never shows an old state as current.
- **Connect first.** A small inline script at the top of the page opens the WebSocket before anything else runs.
- **Press before connect.** A press in the first moments waits in a queue for at most 1 second. After that it is dropped, and the button shows that it was not sent. A D-pad press that arrives late is worse than a lost press.
- A service worker needs HTTPS. See [[#Network and access]].

### The back button, and blank screens

On Android, an app on the home screen that the back button closed can open again as a blank screen: Chrome brings the page back from its back-forward cache with nothing drawn. Other web apps on the same phone do it too, so it is Chrome, not Armrest. Two things keep the remote from it:

- The back button stays in the remote. It closes search, the ambient view or the text field; on **pad** it is back on the device of the pad; on another page it goes to **pad** (or **watch**). Chrome skips a history entry made without a touch, so the entry that catches back is made again at the next touch. Home, or the app switcher, leaves the remote.
- A page that comes back from the back-forward cache loads again (`pageshow` with `persisted`). It comes from the cache of the service worker, so this is fast.

## Instant presses

- **React on finger down, act on the tap.** A round button changes its look on `pointerdown`, and acts when the finger lifts on it without a pull, so a swipe across the buttons moves the page and presses nothing. The volume buttons act on `pointerdown`, as they repeat while held. Keys of the pad act on finger down: a swipe sends key down at once. The page turns off double-tap zoom and the touch delay (`touch-action: none`).
- **React in the same frame.** The button changes its look at finger down, before the server answers. A short flash shows the acknowledgement of the server. An error shows on the button, with a retry.
- **Small messages.** A key is a few bytes on a WebSocket that is already open. The server sends it at once on its open connection to the device (TCP no-delay).
- **True hold.** Finger down sends key down, and finger up (or cancel) sends key up. While the finger is down, the phone sends a small heartbeat. If the heartbeats stop, the server sends key up, so a key never stays down.
- **The pad.** A tap selects. A swipe moves one step. A swipe that stays down repeats, faster the longer it stays. Large buttons for Back, Home, and Menu are under it.
- **Wi-Fi sleep.** A phone's Wi-Fi radio sleeps between packets, and the first packet after a pause can wait 100 ms or more. While the app is open and visible, it sends a tiny ping a few times each second to keep the radio awake. *To measure:* the cost in battery, and the gain in latency.
- Haptics: Android browsers support `navigator.vibrate`. iOS Safari does not, so on iOS the feedback is visual only.

## Keyboard input

- The Pad screen has a **Type** button. It opens the phone keyboard in a text field. Each change in the field goes to the Shield at once: with the IME messages of the Android TV Remote protocol, or as keys of the Bluetooth keyboard of the bridge ([[devices#NVIDIA Shield]]). The dictation of the phone keyboard works too.
- When an app on the Shield opens a text field, the Shield tells the remote (in the Android TV Remote protocol). The phone can then show the keyboard by itself. *To verify.*
- For Jellyfin and Roon, the Browse screen searches in Armrest and starts playback on the right device. That is faster than typing on the Shield at all.

## NFC

- The NFC tag holds the HTTPS URL of the remote: `https://armrest.<tailnet>.ts.net/`. A tag can open a page: `?page=pad`, `?page=now`, `?page=apps` or `?page=room`.
- Android: a tag opens the URL. When Chrome installed the app as a WebAPK, the URL opens in the installed app. Chrome installs a WebAPK only with PNG icons in the manifest, so the manifest has 192 and 512 px PNG icons. *To verify.*
- iPhone: a tag shows a banner, and a tap opens the URL in Safari, not in the home-screen app. So the page in Safari must be as fast as the installed app. It is, because the service worker works in Safari too.

## The couch device

An Android phone or small tablet that stays on the couch and on a charger:

- The web app in kiosk mode (for example, a screen-pinned browser or a kiosk launcher).
- The screen stays on dimly, or wakes when someone picks the device up.
- Later, a small native Android app can use the physical volume buttons, and can act as a Bluetooth keyboard for the Shield ([[devices#The phone as a Bluetooth keyboard (later)]]).

## Old browsers: the lite page

Old browsers, such as Internet Explorer 11 on Windows Phone 8.1 (a Lumia 930), cannot run the web app. Before its own script runs, the page tests for CSS variables and `Promise`, and sends a browser without them to `/lite`.

- The lite page (`lite.html`, `lite.css`, `lite.js`) is plain ES5, with no CSS variables, no grid and no service worker. It talks the same protocol as the web app, and shares the glyphs of the tiles (`icons.js`).
- It has the pages watch, pad, now, apps and room, and the volume. It has no panorama, no ambient view, no pull of the pages and no pad gestures: a swipe on the pad moves and holds, and a tap selects at once.
- The hardware Back key of the phone sends back to the device: the page keeps one history entry above itself.
- Old phones do not trust the certificate of the tailnet name, so they open the plain HTTP address on the LAN (`http://<sidecar address>:8080/lite`).
- On Windows 10 Mobile, `examples/windows-phone-lockdown.xml` locks the phone to Edge, as a remote that guests cannot leave. Windows Phone 8.1 has no lockdown file: Apps Corner (Settings) is the nearest.
- `node scripts/check-lite.mjs <base URL> <output dir>` drives the lite page in headless Chromium against the demo, with `window.CSS` taken away. It is not Internet Explorer: test changes on the phone.

## Later: native apps

- Android: the volume buttons, real haptics, a quick tile, and a lock screen control.
- iOS: haptics, a widget, and a Live Activity for what plays now. Not in the first version.

Both would use the same WebSocket protocol as the web app, so the server needs no change.

## Network and access

- The remote is used at home, so it is served on the LAN. The server has a LAN address (on the macvlan network, as the Roon services have).
- Guests on the LAN must use it with no account and no tailnet ([[design-questions#Q3]]). The service worker needs HTTPS. The URL is the MagicDNS name of the server on the tailnet ([[design-questions#Q11]]), and the server serves the Tailscale certificate of that name.
- The Go server gets the certificate from the tailscaled of its Tailscale sidecar, over the LocalAPI socket ([[0001-certificate-from-the-sidecar]]). It serves the same certificate on two listeners: the tailnet, and its LAN address. Tailscale renews the certificate.
- Only the tailnet resolves a MagicDNS name. For a guest phone, the router has a local DNS record that points the same name to the LAN address of the server ([[design-questions#Q13]]). A phone on the tailnet gets the tailnet address, and it works too.
- Risk: a phone that uses its own DNS does not see the local record. Examples are Android Private DNS with a fixed provider, and possibly iCloud Private Relay. Then the page does not load. *To verify* on one iPhone and one Android phone. The NFC tag cannot fix this, because it holds a name, not an address.
- Use of the remote needs no sign-in. A change to the setup is a change to the setup file in git, not something the remote can do.
- Risk: every device on the LAN can press buttons, also smart devices that are not trusted. If the home has a separate network for such devices, the server accepts connections only from the main network and the guest network.
