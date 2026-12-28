# Search (draft)

Status: design only. Search is not to be built yet (decided 2026-12-27); keep this draft for when it is. Nothing here is built. The pictures are made with `docs/drafts/search.html` (made-up results): `docs/renders/search-*.png`. Issue: [[browse-and-search]].

## Goal

Find a film, a show, an album or a video from the phone, and play it with one tap, on the right device. It must be faster than typing on the Shield, with the fewest taps ([[ui#Taps for each action]]): open search (1), type, tap a result (1).

## Where it lives

A search glass at the top right of every page, in the accent color. A tap opens the search page over the page you are on, with the field focused, so the keyboard opens at once. Back, or a swipe right, closes it.

Before you type, the page shows your recent searches (`search-empty.png`). A tap on one searches again.

## Results

Results come as you type, 250 ms after the last letter. The server asks every source at the same time and sends each group as soon as its source answers, so a slow source never holds back a fast one (`search-results.png`):

| Group | Source | One tap on a result |
|---|---|---|
| watch | Jellyfin (films, shows) | A film plays from the start, or from where it stopped. A show plays the next episode that is not watched. |
| music | Roon (artists, albums, tracks) | Plays now in the Home Audio zone. |
| youtube | YouTube Data API | Opens the video on the Shield. |

Filters under the field (all, watch, music, youtube) narrow the list to one group (`search-music.png`). A result tilts toward the finger while it is down, as the tiles do, and its title takes the accent color. It does not fill with white: in a list the fill is too loud.

A hold on a result gives the second actions: for music, play next and add to queue; for a show, open the show in Moonfin instead of playing.

When a source has no key or does not answer, its group says so in one quiet line ("youtube: no key"), so a result that is missing is never a silent gap.

## After the tap

The remote goes to **now** at once and shows the steps of the start, as the activities do (`search-starting.png`): the soundbar and its input, the Shield, the app, then the title playing. When the room is off, the tap starts the activity first. Music starts the music activity; the Shield turns off when Roon plays.

## How it plays

- **Jellyfin:** with Moonfin open on the Shield, the server asks Jellyfin to play the item on the Moonfin session (Sessions API). With Moonfin closed, it opens Moonfin with its deep link, `moonfin://play?id=<item>`.
- **YouTube:** the deep link `https://www.youtube.com/watch?v=<id>` opens the video in the YouTube app of the Shield.
- **Roon:** the browse API of Roon: search, then the play action of the result, in the zone of the room.

## Speed and cost

- The server keeps a session to each source, so a search is one request each. Results are cached for a minute.
- A YouTube search costs 100 of the 10,000 free units of a day. The YouTube group asks only after 3 letters, and only once you stop typing for 600 ms, so a normal evening stays far under the limit.
- The page is part of the app, so it must fit in the size budget (`TestSizeBudget`).

## Open questions

- Should a show play the next episode (one tap), or open the show (two taps, but you choose)? The draft plays the next episode, and a hold opens the show.
- Should search also be on the Shield's own keyboard? When the Shield asks for text, the field opens on the pad (built); search on the phone is a second way, not a replacement.
