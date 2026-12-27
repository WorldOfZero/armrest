---
title: "Build the native Android app for the couch device"
state: open
resolution:
priority: low
effort: large
tags: [client, android]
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

# Build the native Android app for the couch device

## Summary

A small native Android app for the dedicated couch device: kiosk, every physical key, and the same page.

## Context

The web app cannot get the volume keys or Back, and Android opens NFC links in a browser unless Chrome installed the app as a WebAPK. A native app can. Candidate devices: a keypad phone with a D-pad (Duoqin F22 Pro or its successor), or a Pixel 8a. See [[clients#The couch device]].

## Acceptance criteria

- [ ] The app shows the remote page (a WebView of the server), and opens it from its cache with no network wait.
- [ ] It is the home app and runs in lock task mode (kiosk): it starts on boot, keeps the screen on while charging, and a guest cannot leave it.
- [ ] The volume keys step the volume of the room, Back sends back to the pad device, and the D-pad, OK and number keys work the pad and the app tiles.
- [ ] An NFC tag with the remote URL opens the app.
- [ ] check: the app builds, and a test on a device shows each key reach the server

## Out of scope

An iPhone app. A second UI: the app shows the web page.

## Notes

<Record progress, findings, and open questions here while the work continues.>

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
