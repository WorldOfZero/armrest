# Search

Status: built in 0.1.15 for Jellyfin, Roon and YouTube. Issue: [[browse-and-search]]. The pictures are of the demo (made-up results): `docs/renders/search-*.png`.

## Goal

Find a film, a show, an album or a video from the phone, and play it with one tap, on the right device. It must be faster than typing on the Shield, with the fewest taps ([[ui#Taps for each action]]): open search (1), type, tap a result (1).

## Where it lives

A search glass at the top right of every page. A tap opens search over the page you are on, with the field focused, so the keyboard opens at once. The cross, or Escape, closes it.

Before you type, the page shows your last six searches (`search-empty.png`). A tap on one searches again. They stay on the phone.

## Results

Results come as you type, 300 ms after the last letter. The server asks every source at the same time and sends each group as soon as its source answers, so a slow source never holds back a fast one (`search-results.png`). A group says "searching" until its source answers, and a quiet line when it has nothing, did not answer, or is off ("no key"): a missing result is never a silent gap.

| Group | Source | One tap on a result |
|---|---|---|
| watch | Jellyfin: films and shows | A film plays from where it stopped. A show plays its next episode that is not watched. They play on the Moonfin session of the Shield; when Moonfin is closed, it opens first, and the play waits for its session. |
| music | Roon: albums, artists, tracks, playlists (the library and the streaming services of Roon) | Plays now in Home Audio, and starts the music activity. |
| youtube | YouTube Data API: videos | Opens the video in the YouTube app of the Shield. |

The words under the field (all, watch, music, youtube) narrow the list to one group (`search-music.png`, `search-youtube.png`). A result tilts toward the finger while it is down, and its title takes the accent color; it does not fill with white. After the tap, the remote shows **now** (`search-played.png`). When the room is off, the tap starts the activity of the device first.

## Sources

Search is a small engine with one interface for every service (`internal/search`): a source finds results for a query and plays a result, with an opener that the room gives it (open the app or a link on its device, and start its activity). A new service is a new source and a new `source:` kind in the setup; the engine, the server and the page do not change. The shape follows the federated search of taildash (each source answers on its own, and each group streams as it comes), without its account links and tailnet nodes, which a remote of one room does not need.

The setup lists the sources in the order of the page:

```yaml
search:
  - { source: jellyfin, label: watch, device: shield, app: moonfin }
  - { source: roon, label: music, device: music, activity: music }
  - { source: youtube, label: youtube, device: shield }
```

- **Jellyfin:** `/Items` with `searchTerm`, films and series. Play: the session of the client that takes remote control (`match` of the `jellyfin` setup), `/Shows/NextUp` for a series, the position of the user, then `POST /Sessions/<id>/Playing?playCommand=PlayNow`.
- **Roon:** the browse API (`com.roonlabs.browse:1`, hierarchy `search`) in its own session key, so it does not move the browse of a Roon app. The item keys of Roon last only while the browse stays at their level, so a play runs the search again, finds the same item, and follows "Play Album" (or the track) and "Play Now" in the zone.
- **YouTube:** `search.list` of the Data API. Each search costs 100 of the 10,000 free units of a day, so the source is asked only from three letters, and each answer is kept a minute. Play opens `https://www.youtube.com/watch?v=<id>` on the Shield, which Android TV opens in the YouTube app.
- **Crunchyroll:** not a source. It has no public API: the only search is the private API of its apps, with a client id taken from the app, which can break at any time and is outside its terms. Its tile still opens the app.

## Not yet

- A hold on a result for the second actions (play next, add to queue, open the show instead of playing).
- Search on the lite page.
