---
title: "Choose the fast path to the Shield"
state: open
resolution:
priority: high
effort: medium
tags: [spike, shield]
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

# Choose the fast path to the Shield

## Summary

Measure the Android TV Remote protocol v2 and a Bluetooth LE keyboard on the Shield, for keys, holds, text input and wake, and choose the main path.

## Context

Speed is the main goal ([[0001-hybrid-server]]), so the Shield gets a direct adapter. The paths are in [[devices#NVIDIA Shield]], and the phone side in [[clients#Instant presses]] and [[clients#Keyboard input]]. The Bluetooth path uses the room bridge, which is approved ([[design-questions#Q10]]). The spike is a small Go program that pairs with the Shield, keeps the connection open, and sends keys and text. Measure the time with a high-speed phone camera on the screen, or from the log of the Shield (adb logcat input events).

## Acceptance criteria

- [ ] The note gives the time from send to the input event on the Shield, for a D-pad key over Android TV Remote v2, over 100 presses (median and p95).
  check: `grep -q "dpad-atvr-p95" design/measurements.md`
- [ ] The note says if a long press (start and end) gives a hold that stops when the key is released, on the home screen and in Jellyfin.
- [ ] The note says if IME text edits type into the search of the Shield home, Jellyfin, YouTube, and Netflix, and if the Shield tells the remote when a text field opens.
- [ ] The note says if Home Assistant and the Armrest server can both stay connected to the Shield.
- [ ] The note gives the same numbers for a Bluetooth LE keyboard, and says if a Bluetooth key wakes the Shield.
- [ ] A decision record in design/decisions/shield/ chooses the main path and the fallback.

## Out of scope

The phone as a Bluetooth keyboard (a native Android app).

## Notes

2026-12-27: The adapter is written (internal/atvremote) and tested against a fake device only. To check on the Shield: SetText sends the whole field with an IME batch edit, but androidtvremote2 treats it as an insert at the cursor, so the text may double; the cursor counts UTF-16 units; WAKEUP and SLEEP key codes for power; the end of text-field focus.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
