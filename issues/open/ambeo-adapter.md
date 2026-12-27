---
title: "Control the AMBEO Soundbar Max directly"
state: open
resolution:
priority: high
effort: medium
tags: [soundbar]
created: 2026-12-27
closed:
owner:
approver:
bookmark:
workspaces: []
metadata: {}
deferred-from:
parent:
depends-on: []
remote:
---

# Control the AMBEO Soundbar Max directly

## Summary

Add an adapter that controls the soundbar over its local HTTP API: power, input, volume and mute, with the observed state. Volume is the most used control, and Home Assistant cannot give it now.

## Context

Home Assistant has only the Cast entity of the soundbar (`media_player.apollo_ambeo`). On 2026-12-27 it showed `off` with no volume while the Shield played through the soundbar: the Cast state is the state of a Cast session, not of the soundbar. So the remote shows a soundbar that is off, and the volume has no level. The community integration ha-ambeo_soundbar is not installed. The soundbar is at 192.168.1.130 (UniFi). See [[devices#Sennheiser AMBEO Soundbar Max]] and [[spike-ha-latency]].

A direct adapter is faster than the integration ([[0001-hybrid-server]]) and needs no change in Home Assistant. pyambeo and ha-ambeo_soundbar show the API.

## Acceptance criteria

- [ ] `internal/ambeo` controls power, input, volume and mute, and reports the observed state, tested against a fake soundbar.
  check: `go test ./internal/ambeo`
- [ ] On the real soundbar, a volume step acts in less than 100 ms, and the remote shows the level.
- [ ] The setup of the media room uses the adapter, with the inputs of the Shield and the Xbox.

## Out of scope

- Sound modes and the subwoofer level.

## Notes

## Resolution
