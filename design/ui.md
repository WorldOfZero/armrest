# UI

Status: Draft. Issue: [[first-slice]].

The UI has three requirements, in this order: speed, clarity, and the least number of taps for each action. The style follows the Zune and Windows Phone 7 (Metro) style: text is the interface, with no chrome, no shadows, and no gradients. That style is also fast to draw. It needs no images and no fonts to load, and one flat color fill is cheap.

## Rules of the style

- **Black background, white text, one accent color.** Black saves power on OLED phones, and it does not light up a dark room. The accent shows what you can act on and what is active. The accent is magenta (`#ff0097`, a Windows Phone 7 accent). While an app with a tile is on the screen of the activity device, the accent is the color of its tile (YouTube red, Crunchyroll orange), and it fades there in 0.4 s; with the room off, or an app with no tile, it is the accent of the room again.
- **Search is one tap from every page.** A glass at the top right opens search over the page ([[search]]).
- **Typography is the structure.** Headers are large, thin, and lowercase ("now", "pad", "watch", "room"). The header of the next page shows partly at the right edge of the screen, so you can see that there is more (the pivot of Windows Phone 7).
- **Flat, square, full-width targets.** No borders on lists. A row is at least 64 px high. Transport buttons are outlined circles, as in the app bar of Windows Phone 7.
- **Motion is short and has a purpose.** A pivot slides in 180 ms, always from the side of the move: forward from the right, back from the left. A press shows in the same frame as the finger: a round button and a volume button invert (white fill, black icon) while the finger is down; a tile and a row of watch tilt toward the finger (the "tilt" effect of Metro) and come back when it lifts. A page follows the finger when you pull it, and the headers follow at half its speed, as in a Windows Phone panorama. Behind every page is the art of what plays, dark and blurred; it moves a little for each page. After 30 s with no touch on **now**, the ambient view shows: the art, the title in large thin type that drifts slowly, and the position, as on the Zune; a tap closes it and does nothing else (`?ambient=<seconds>` changes the wait). There is no other animation.
- **Text says the state.** "projector warming up" is clearer than an icon. An assumed state is in grey italic, and an observed state is in white.

## Layout

```
 ARMREST · MEDIA ROOM               ← small caps, grey
 pad  now  watch  ro                ← pivot headers, the current one white
 ┌──────────────────────────────┐
 │                              │
 │     the page                 │
 │                              │
 └──────────────────────────────┘
  –        32        +             ← volume, on every page
```

## Pages

| Page | What it has |
|---|---|
| **watch** | The activities as a list of large words: "shield", "xbox", "music", "off". Each has a grey line below, such as "jellyfin · youtube". The active one is in the accent color, and its grey line shows what plays now, such as "youtube · the title", with the thumbnail at the right. One tap starts it. |
| **pad** | At the top, what plays now on the device of the pad: the thumbnail, the title, and the app and the subtitle (for YouTube, the channel). A tap on it opens **now**. When nothing plays, the line names the device and its app. Below is a large touch area. A tap selects, a swipe moves one step, and a swipe that stays down repeats. Under it is one row: back, home, menu, type, and play-pause. "type" opens the phone keyboard, and the text goes to the device as you type. Go on the phone keyboard is enter on the device, which sends a search; a clear button at the end of the field deletes all of the text, on the device too. When the device shows its own keyboard (a search field on the Shield), the phone opens the text field by itself, on the pad, with no tap: Chrome on Android opens the keyboard, and on an iPhone one tap on the field opens it. Two gestures on the touch area: a double tap is play-pause, and a tap of two fingers is back. While something is loaded on the device of the pad, a tap waits 250 ms before it selects, to tell it from a double tap; in menus a tap selects at once. The page shows only while the activity has a pad device: music has none, so it has no pad page. Besides the headers and the buttons under the pad, a swipe of two fingers moves the page (the second finger may land up to 250 ms after the first); both fingers must stay down and move the same way, so a thumb or a palm that brushes the glass does not turn a swipe into a page change. A swipe from the edge of the pad is a key like any other (a pull from the edge moved the page in 0.1.14, but a swipe to the right starts at the left edge). On Android, a swipe from the edge of the screen is also the back gesture: a back that comes just after a touch of the pad is taken as that swipe, and does not send back. |
| **now** | What plays now: the art, the title in large thin text, the subtitle, the position, and previous, play-pause, and next. The position bar seeks: a finger on the bar shows a dot and the new time, and the seek goes when the finger lifts. The bar keeps the new position at once. When the device of the activity has nothing, now shows a device that plays, such as Roon started from its own app while the Shield is on, and its controls go to that device. For a film or a video, the row around play-pause skips back 10 s and on 30 s; previous and next are in the row below, with subtitles. For music the row is previous, play-pause, next. A skip shows the new position at once, so quick taps add up. For music (Roon), the cover that plays is large and in front; the covers of the next three tracks sit behind it, centred on it, each smaller and fainter, and peek out to its right: a hint of what comes next. When the track changes, the covers move: the cover that ended goes out to the left, the next comes forward and grows, and a new one fades in at the back. Under the title, three words in thin text change the view: **playing** (the bar and the buttons), **queue** (the tracks, with the one that plays in the accent; a tap plays from that track), and **lyrics** (the line that sings now is white and a little larger, and stays a third of the way down; the other lines are dim). In queue and lyrics the covers become small. The Roon API does not tell who added a track. |
| **apps** | The apps of a device as the tiles of Windows Phone 7: a square of one color each, a white glyph at the exact centre (`icon` in the setup, or else a large thin initial), and the name at the bottom left. A glyph is a white trace of the real icon of the app (youtube, crunchyroll, tailscale, moonfin, movie-night), or a generic outline. One tap opens the app and shows **pad**. When the room is off, the tap first starts the activity of the device. The page shows only when a device has apps (`apps` in the setup). |
| **room** | First the controls (`controls` in the setup: lights, switches and covers such as blinds), then the scenes, as square tiles (the tiles of Windows Phone 7). A control tile is in the accent color when it is on or open, and dark when it is off or closed, with the state that Home Assistant reports under its name. The glyph shows the state too, and animates the change once: the rays of a bulb draw out and its glass fills, and the slats of blinds roll up to the rail behind the bar, or drop from it. While Home Assistant reports blinds opening or closing, the bar pulses. The lite page draws the state in the glyph without the motion. One tap turns a light on or off, or opens or closes the blinds. A control is outside the activities: it never turns the TV or another device on or off. One tap turns a scene on. |

When an activity starts, a progress line shows at the top of every page, one word for each device: "soundbar ✓  projector warming  shield ✓". When the room does not match the activity, the line says so and has **fix**.

## Where the app opens

The app opens on the page that the person most likely needs, so the first action often takes one tap:

| The room | The app opens on |
|---|---|
| Off | watch |
| A watch activity (Shield, Xbox) | pad |
| A listen activity | now |
| Used in the last 2 minutes | the last page |

## Font

Selawik, the open font of Microsoft with the metrics of Segoe UI, in light, regular and semibold. The service worker caches it with the page, and the first paint does not wait for it (`font-display: swap`). A device with Segoe UI uses Segoe UI.

## Taps for each action

From the moment the app is open. The goal is one tap for the common actions.

| Action | Taps |
|---|---|
| Start watching the Shield (room off) | 1 |
| A D-pad press (Shield or Xbox active) | 1 |
| Play or pause | 1 |
| Seek (now page) | 1 drag |
| Subtitles on or off (now page, in the apps that know the captions key); for 8 s after, the same button closes the subtitles panel with back | 1 |
| Open an app on the Shield, also from off (apps page) | 1 |
| A volume step, or mute (tap the number) | 1 |
| Type a search on the Shield | 1, then type |
| Send the search (Go on the phone keyboard) | 1 |
| Skip back 10 s or on 30 s (now page) | 1 |
| Play or pause the music (listen active) | 1 |
| Fix the room after a change by hand | 1 |
| Change from the Shield to the Xbox | 2 (swipe right on the headers, tap "xbox") |
| Turn everything off | 2 (swipe to watch, tap "off") |
| Turn on a scene | 2 (swipe right from watch, or tap "room", then the tile) |
| Lights on or off, blinds open or closed | 2 (as a scene) |
| Find and play a film, a show, music or a video | 2 (the search glass, type, tap the result; [[search]]) |

A pull moves the page with the finger; past a quarter of the width, or a flick, it goes to the next page, else it springs back. A pull starts anywhere but the pad area, the text field, the volume and the seek bar. On the pad page that leaves the headers, the line of what plays, the round buttons, and the space under them: the pad ends above the bottom of the page for that. A round button, a tile and a row of watch act on the tap, when the finger lifts on them with no pull: they share the page with the pull, so a swipe across them moves the page and presses nothing (a round button that acted on finger down pressed by mistake at the start of a swipe). They still invert or tilt in the same frame as the finger. The volume buttons act on finger down, as they repeat while held. The pages form a ring in the order of the table: watch, pad, now, apps, room. Pad and now are next to each other, as a swipe goes between them most. The page before "watch" is "room". A swipe to the left, or a tap on a header, always moves forward, also from "room" to "watch".

The volume buttons repeat while held, and after 1 s each repeat moves two steps. The number on the phone is the level that Armrest asks for: it moves at once, looks assumed until the device reports that level, and a report of an older level does not move it back. A drag on the number, left or right, sets the level, one step for each 6 px; a tap on it mutes. When the device sets a level (Roon, the soundbar, Home Assistant), the phone sends the level and not a step, and the server sends only the last level, so the volume stops when the press stops. A Roon zone of more outputs moves each output by the same amount.

## Speed

See [[clients#Speed targets]]. In the UI this means:

- Plain JavaScript, no framework, and one file. The server inlines it into the page.
- A control reacts on `pointerdown` in the same frame.
- A press that changes a state shows the change in the same frame as a guess: play-pause flips its icon, and a control tile flips. A guess looks assumed (faded) until the observed state agrees, and it ends after 3 s when the state never agrees.
- A swipe on the pad becomes a key after 18 px.
- Keys through Home Assistant go out without a wait for the result of the key before them (`Fire`), and with `delay_secs` 0.
- A page change shows only the new page, and slides it in with `transform`. Nothing changes the layout during a slide.
- Images (art) load after the text, and their size is fixed, so nothing moves when they arrive.
