---
title: "Build the first slice"
state: closed
resolution: completed
priority: high
effort: x-large
tags: [feature, server, web]
created: 2026-12-27
closed: 2026-12-27
owner: claude
approver:
bookmark: samw/ai/first-slice
workspaces: []
metadata: {}
deferred-from:
parent:
depends-on: []
remote:
---

# Build the first slice

## Summary

Build the Go server, the web app, a demo mode, and the Home Assistant adapter, so the remote works for the media room.

## Context

See [[0002-build-the-first-slice]], [[vision]], [[ui]], [[protocol]], [[activities]], and [[devices]]. Speed, clarity, and the least number of taps are the main requirements of the UI.

## Acceptance criteria

- [x] The server builds and its tests pass. [last-run:: 2026-12-27] ✅ 2026-12-27
  check: `go test ./...`
- [x] The web app is less than 30 KB compressed. [last-run:: 2026-12-27] ✅ 2026-12-27
  check: `go test ./internal/web -run TestSizeBudget`
- [x] The demo mode starts with no devices and serves the app. [last-run:: 2026-12-27] ✅ 2026-12-27
  check: `go test ./internal/server -run TestDemoServes`
- [x] Each main action takes the number of taps in [[ui#Taps for each action]] or fewer.
- [x] Renders of the main screens are in docs/renders/. [last-run:: 2026-12-27] ✅ 2026-12-27
  check: `ls docs/renders/now.png docs/renders/pad.png docs/renders/watch.png`

## Out of scope

tsnet and the Tailscale certificate, the Android TV Remote v2 adapter in use on a real Shield, the room bridge firmware, Jellyfin.

## Notes

2026-12-27: Built the Go server (room, reconciler, hold emulation, command queues), the web app (plain JS, 8 KB compressed, Metro style), the demo mode, and the adapters for Home Assistant, Android TV Remote v2 (Shield), and Roon (ported from TailDash). Renders in docs/renders. Checked the taps of each action against ui.md; a swipe on the headers changes the page, so the pad page keeps 2 actions for a change of activity. Nothing is tested on the real devices: the spikes and verify-roon-zone do that. Deferred: deploy-on-minerva, tsnet-certificate, reload-setup-file, browse-and-search, jellyfin-now-playing, room-bridge-firmware.

## Resolution

The first slice is built and its checks pass: the server, the web app, the demo mode, and the adapters for Home Assistant, the Shield (Android TV Remote v2), and Roon. Decision [[0002-build-the-first-slice]]. Not tested on real devices; follow-ups are deploy-on-minerva, tsnet-certificate, reload-setup-file, browse-and-search, jellyfin-now-playing, room-bridge-firmware, verify-roon-zone, and the spikes.

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
