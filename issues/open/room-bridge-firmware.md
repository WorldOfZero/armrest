---
title: "Build the room bridge firmware"
state: open
resolution:
priority: medium
effort: large
tags: [bridge, xbox, shield]
created: 2026-12-27
closed:
owner:
approver:
bookmark:
workspaces: []
metadata: {}
deferred-from: "[[first-slice]]"
parent:
depends-on: ["[[spike-xbox-control]]"]
remote:
---

# Build the room bridge firmware

## Summary

Firmware for the ESP32 room bridge: HDMI-CEC keys for the Xbox and a Bluetooth LE keyboard for the Shield, with the protections of [[devices#Protect eARC and CEC]].

## Context

See [[devices#The room bridge]] and [[0002-avoid-ir]]. The server talks to the bridge over the LAN and needs a bridge adapter.

## Acceptance criteria

- [ ] The bridge sends Xbox keys over CEC with a true hold, and releases the CEC wire on a fault.
- [ ] An Armrest adapter for the bridge implements device.Holder for the Xbox.

## Out of scope

<List related work that this issue does not include. Create a separate issue for each item that someone must do later.>

## Notes

<Record progress, findings, and open questions here while the work continues.>

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
