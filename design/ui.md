# UI

Status: Draft. Issue: [[first-slice]].

The UI has three requirements, in this order: speed, clarity, and the least number of taps for each action. The style follows the Zune and Windows Phone 7 (Metro) style: text is the interface, with no chrome, no shadows, and no gradients. That style is also fast to draw. It needs no images and no fonts to load, and one flat color fill is cheap.

## Rules of the style

- **Black background, white text, one accent color.** Black saves power on OLED phones, and it does not light up a dark room. The accent shows what you can act on and what is active. The accent is magenta (`#ff0097`, a Windows Phone 7 accent).
- **Typography is the structure.** Headers are large, thin, and lowercase ("now", "pad", "watch", "room"). The header of the next page shows partly at the right edge of the screen, so you can see that there is more (the pivot of Windows Phone 7).
- **Flat, square, full-width targets.** No borders on lists. A row is at least 64 px high. Transport buttons are outlined circles, as in the app bar of Windows Phone 7.
- **Motion is short and has a purpose.** A pivot slides in 180 ms, always from the side of the move: forward from the right, back from the left. A pressed control tilts and dims for one frame at finger down (the "tilt" effect of Metro), so you see the press at once. There is no other animation.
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
| **pad** | At the top, what plays now on the device of the pad: the thumbnail, the title, and the app and the subtitle (for YouTube, the channel). A tap on it opens **now**. When nothing plays, the line names the device and its app. Below is a large touch area. A tap selects, a swipe moves one step, and a swipe that stays down repeats. Under it is one row: back, home, menu, type, and play-pause. "type" opens the phone keyboard, and the text goes to the device as you type. |
| **apps** | The apps of a device as the tiles of Windows Phone 7: a square of one color each, a white outline glyph in the middle (`icon` in the setup, or else a large thin initial), and the name at the bottom left. A glyph is a white trace of the real icon of the app (youtube, crunchyroll, tailscale, moonfin, movie-night), or a generic outline. One tap opens the app and shows **pad**. When the room is off, the tap first starts the activity of the device. The page shows only when a device has apps (`apps` in the setup). |
| **now** | What plays now: the art, the title in large thin text, the subtitle, the position, and previous, play-pause, and next. The position bar seeks: a finger on the bar shows a dot and the new time, and the seek goes when the finger lifts. The bar keeps the new position at once. |
| **room** | First the controls (`controls` in the setup: lights, switches and covers such as blinds), then the scenes, as square tiles (the tiles of Windows Phone 7). A control tile is in the accent color when it is on or open, and dark when it is off or closed, with the state that Home Assistant reports under its name. One tap turns a light on or off, or opens or closes the blinds. A control is outside the activities: it never turns the TV or another device on or off. One tap turns a scene on. |

When an activity starts, a progress line shows at the top of every page, one word for each device: "soundbar ✓  projector warming  shield ✓". When the room does not match the activity, the line says so and has **fix**.

## Where the app opens

The app opens on the page that the person most likely needs, so the first action often takes one tap:

| The room | The app opens on |
|---|---|
| Off | watch |
| A watch activity (Shield, Xbox) | pad |
| A listen activity | now |
| Used in the last 2 minutes | the last page |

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
| Play or pause the music (listen active) | 1 |
| Fix the room after a change by hand | 1 |
| Change from the Shield to the Xbox | 2 (swipe right on the headers, tap "xbox") |
| Turn everything off | 2 (swipe to watch, tap "off") |
| Turn on a scene | 2 (swipe right from watch, or tap "room", then the tile) |
| Lights on or off, blinds open or closed | 2 (as a scene) |

A swipe works anywhere but the pad area, the text field, and the volume. On the pad page, the headers take the swipe. The pages form a ring, so the page before "watch" is "room". A swipe to the left, or a tap on a header, always moves forward, also from "room" to "watch".

## Speed

See [[clients#Speed targets]]. In the UI this means:

- Plain JavaScript, no framework, and one file. The server inlines it into the page.
- A control reacts on `pointerdown` in the same frame.
- A press that changes a state shows the change in the same frame as a guess: play-pause flips its icon, and a control tile flips. A guess looks assumed (faded) until the observed state agrees, and it ends after 3 s when the state never agrees.
- A swipe on the pad becomes a key after 18 px.
- Keys through Home Assistant go out without a wait for the result of the key before them (`Fire`), and with `delay_secs` 0.
- A page change shows only the new page, and slides it in with `transform`. Nothing changes the layout during a slide.
- Images (art) load after the text, and their size is fixed, so nothing moves when they arrive.
