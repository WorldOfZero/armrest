---
title: "Measure the latency of the Home Assistant path"
state: open
resolution:
priority: high
effort: small
tags: [spike, soundbar, client]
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

# Measure the latency of the Home Assistant path

## Summary

Measure the time from a press to the effect on the soundbar through Home Assistant and directly, and the delays of the phone and the Wi-Fi, to choose the adapter of the soundbar and to check the latency budget.

## Context

Draft C is accepted with speed as the main goal ([[0001-hybrid-server]]). A device on the fast path gets a direct adapter when it is faster than Home Assistant. The Shield is measured in [[spike-shield-input]]. This spike is a small Go program on the home network that sends commands with the Home Assistant WebSocket API and to the local API of the soundbar, and records the times. It also measures a phone on Wi-Fi with a test page ([[clients#Instant presses]]).

## Acceptance criteria

- [ ] The note gives the time for a soundbar volume step through Home Assistant and through the local API of the soundbar, over 100 steps (median and p95).
  check: `grep -q "volume-ha-p95" design/measurements.md && grep -q "volume-direct-p95" design/measurements.md`
- [ ] The note gives the round trip of a WebSocket message from a phone on Wi-Fi to the server, after a pause of 5 s, with and without a keep-awake ping (median and p95).
  check: `grep -q "phone-rtt-idle-p95" design/measurements.md && grep -q "phone-rtt-ping-p95" design/measurements.md`
- [ ] The note gives the time from a tap on the NFC tag (and on the icon) to the first drawn screen of a test page with a service worker, on one iPhone and one Android phone.
- [ ] A decision record in design/decisions/soundbar/ chooses the adapter of the soundbar.

## Out of scope

The Shield: [[spike-shield-input]]. The Xbox: [[spike-xbox-control]].

## Notes

<Record progress, findings, and open questions here while the work continues.>

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
