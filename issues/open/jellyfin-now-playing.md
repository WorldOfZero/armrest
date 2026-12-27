---
title: "Show Jellyfin playback from its Sessions API"
state: open
resolution:
priority: medium
effort: medium
tags: [adapter]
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

# Show Jellyfin playback from its Sessions API

## Summary

Read what plays on the Shield from the Jellyfin Sessions API, with art, and control it there.

## Context

Home Assistant and the Android TV Remote protocol give little now-playing data for Jellyfin. See [[devices#Jellyfin]].

## Acceptance criteria

- [ ] The now page shows the title, the art, and the position of a film that plays in Jellyfin on the Shield.

## Out of scope

<List related work that this issue does not include. Create a separate issue for each item that someone must do later.>

## Notes

2026-12-27: Moonfin is the Jellyfin client on the Shield (org.moonfin.androidtv), so the Sessions API covers it too: NowPlayingItem has the id for /Items/{id}/Images/Primary. Needs the URL of the Jellyfin server and an API key. Crunchyroll has no public API for this; it keeps the app tile as its picture.

2026-12-27: Built internal/jellyfin: it polls /Sessions every 2 s with the API key, matches the session of the Shield by device or client name (match), and gives the title (series, s1 e3 · name; film and year; track and artists), the position, and the art through /art/jellyfin/<item>/<tag>. A seek goes to Sessions/<id>/Playing/Seek. The hass now device of the Shield takes it while it plays. Tested against a fake server only. The homelab setup reaches Jellyfin over the tailnet; it needs ARMREST_JELLYFIN_KEY and a policy rule for tag:media. To close: check it with Moonfin on the real Shield.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
