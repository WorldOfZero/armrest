---
title: "Add the browse page for Jellyfin and Roon"
state: open
resolution:
priority: medium
effort: large
tags: [web, feature]
created: 2026-12-27
closed:
owner:
approver:
bookmark:
workspaces: []
metadata: {}
deferred-from: "[[first-slice]]"
parent:
depends-on: []
remote:
---

# Add search for Jellyfin, Roon and YouTube

## Summary

Search Jellyfin, Roon and YouTube on the phone and play the result on the right device, faster than typing on the Shield. Further services plug in as new sources.

## Context

See [[search]] for the design, and [[vision#The main screens]] and [[clients#Keyboard input]]. Roon browse and search are in the Roon extension API ([[devices#Roon]]); Jellyfin search is in its REST API, and its Sessions API starts playback on the Shield ([[devices#Jellyfin]]).

## Acceptance criteria

- [x] A search shows results from each source as it answers, and one tap plays a result (demo, and fakes of each API).
- [ ] One tap plays a Jellyfin film and the next episode of a show in Moonfin on the real Shield, also when Moonfin is closed.
- [ ] One tap plays a Roon album and track in Home Audio on the real Core.
- [ ] One tap opens a YouTube video on the real Shield.
- [x] The page stays inside the size budget of the app.
- [ ] check: `go test ./internal/search ./internal/jellyfin ./internal/roon ./internal/youtube ./internal/server`
- [ ] check: `go test ./internal/web -run TestSizeBudget`

## Out of scope

<List related work that this issue does not include. Create a separate issue for each item that someone must do later.>

## Notes

2026-12-27: Design only for now: the draft is design/search.md, with pictures in docs/renders/search-*.png. Do not build search until it is asked for.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
2026-12-28: Built in 0.1.15 (asked for). The engine is internal/search: one Source interface for every service, after the federated search of taildash, without its account links. Sources: jellyfin, roon (browse API; the extension now asks for com.roonlabs.browse:1), youtube. Crunchyroll is not a source: no public API. Open: the checks on the real devices above, and the hold for second actions.
