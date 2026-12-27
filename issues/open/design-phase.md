---
title: "Design Armrest"
state: open
resolution:
priority: high
effort: large
tags: [design]
created: 2026-12-27
closed:
owner:
approver:
bookmark:
workspaces: []
metadata: {}
deferred-from:
parent:
depends-on: ["[[spike-ha-latency]]", "[[spike-xbox-control]]", "[[spike-shield-input]]", "[[spike-projector-control]]"]
remote:
---

# Design Armrest

## Summary

Complete the design of Armrest, so that the first slice can be built.

## Context

Start with [[vision]] and [[architecture-options]]. The device paths are in [[devices]], activities in [[activities]], clients in [[clients]]. Open questions are in [[design-questions]].

## Acceptance criteria

- [ ] A human answered each question in [[design-questions]], and each answer is in the design.
- [ ] A decision record chooses the architecture.
  check: `ls design/decisions/architecture/0001-*.md`
- [ ] The setup file has a schema and an example for the media room.
- [ ] The WebSocket protocol between the phone and the server is written in design/protocol.md.
- [ ] An issue describes the first slice: the Now, Pad, and Activities screens for the Shield, the soundbar, and the projector, with an app that loads from the cache in milliseconds.

## Out of scope

Native apps. Control from outside the home.

## Notes

2026-12-27: Q1 (projector with eARC), Q2 (no IR blaster), Q3 (LAN guests), and Q6 (hybrid, speed first) answered. New: Q9 projector, Q10 room bridge, Q11 LAN HTTPS. Speed is the main goal: the app boots from a service worker cache in milliseconds, presses act on finger down, the Shield gets a direct adapter with text input (Android TV Remote v2, or Bluetooth LE through the bridge), and an NFC tag on the couch opens the remote.

2026-12-27: Q9 (Epson EH-QS100B; sources go to the soundbar inputs; the projector turns on by CEC over eARC), Q10 (an ESP32 bridge is allowed; avoid IR where possible, [[0002-avoid-ir]]), and Q11 (MagicDNS name with its Tailscale certificate) answered. New: Q12 free soundbar HDMI input for CEC, Q13 local DNS record so LAN guests resolve the MagicDNS name.

2026-12-27: Q12: the soundbar has a free input; concern that the bridge breaks eARC. The bridge uses only the CEC pin, so audio is safe; the risk is the shared CEC wire, which the projector power-on needs. The Xbox spike tests it. Q13 yes: a UniFi local DNS record for the MagicDNS name.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
