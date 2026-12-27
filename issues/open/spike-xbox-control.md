---
title: "Choose the path to the Xbox"
state: open
resolution:
priority: high
effort: small
tags: [spike, xbox]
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

# Choose the path to the Xbox

## Summary

Find a local, fast path for Xbox keys without IR, and a source of its state.

## Context

The Home Assistant Xbox integration uses the cloud, and community reports give delays of seconds. The Xbox connects to an HDMI input of the soundbar, and it accepts navigation keys from a TV remote over HDMI-CEC. The room bridge (an ESP32) can send CEC on a free input of the soundbar ([[design-questions#Q12]]). IR is the last fallback only ([[0002-avoid-ir]]). The Xbox has no Bluetooth for accessories. See [[devices#Xbox]].

## Acceptance criteria

- [ ] The note gives the latency of remote.send_command on the Xbox through the cloud integration (median and p95).
- [ ] The note says if the local wake packet turns the Xbox on, and how fast.
- [ ] The note says if CEC key presses from the bridge reach the Xbox through the soundbar, and gives their latency (median and p95), and if a held key repeats until it is released.
  check: `grep -q "xbox-cec-p95" design/measurements.md`
- [ ] The note says if CEC can turn the Xbox on and off, and if the soundbar keeps its CEC settings.
- [ ] With the bridge on the free soundbar input: eARC audio plays, the projector turns on through CEC from the soundbar 5 times in a row, and the soundbar does not switch to the bridge input. Also after the bridge restarts, and with the bridge powered off but still connected.
- [ ] A decision record in design/decisions/xbox/ chooses the path for keys, power, and state.

## Out of scope

Game controller input.

## Notes

<Record progress, findings, and open questions here while the work continues.>

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
