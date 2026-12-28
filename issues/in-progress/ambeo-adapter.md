---
title: "Control the AMBEO Soundbar Max directly"
state: in-progress
resolution:
priority: high
effort: medium
tags: [soundbar]
created: 2026-12-27
closed:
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

# Control the AMBEO Soundbar Max directly

## Summary

Add an adapter that controls the soundbar over its local HTTP API: power, input, volume and mute, with the observed state. Volume is the most used control, and Home Assistant cannot give it now.

## Context

Home Assistant has only the Cast entity of the soundbar (`media_player.<soundbar>`). On 2026-12-27 it showed `off` with no volume while the Shield played through the soundbar: the Cast state is the state of a Cast session, not of the soundbar. So the remote shows a soundbar that is off, and the volume has no level. The community integration ha-ambeo_soundbar is not installed. The soundbar is at <soundbar address> (UniFi). See [[devices#Sennheiser AMBEO Soundbar Max]] and [[spike-ha-latency]].

A direct adapter is faster than the integration ([[0001-hybrid-server]]) and needs no change in Home Assistant. pyambeo and ha-ambeo_soundbar show the API.

## Acceptance criteria

- [x] `internal/ambeo` controls power, input, volume and mute, and reports the observed state, tested against a fake soundbar. [last-run:: 2026-12-27] ✅ 2026-12-27
  check: `go test ./internal/ambeo`
- [ ] On the real soundbar, a volume step acts in less than 100 ms, and the remote shows the level.
- [ ] The setup of the media room uses the adapter, with the inputs of the Shield and the Xbox.

## Out of scope

- Sound modes and the subwoofer level.

## Notes

2026-12-27: Built internal/ambeo from the API that pyambeo 0.7.0 uses (espresso = the Max): getData/setData on /api, and the event queue (event/modifyQueue, event/pollQueue), so the state comes without polling. Volume is player:volume (0 to 100, the display shows half: the remote shows the display level, one step = 2). Power is powermanager:target; standby and wake are espresso:appRequestedStandby and espresso:appRequestedOnline. The input is espresso:audioInputID (hdmi1 = 0). Tested only against a fake soundbar. The HDMI inputs of the Shield and the Xbox are not known yet.

2026-12-27: First run on the real soundbar (0.1.1): the read and the event queue worked, but a poll that ended with the client timeout marked the soundbar offline every 40 s. A timeout of a poll is no change, as in pyambeo: poll again on the same queue (0.1.2).

## Resolution
