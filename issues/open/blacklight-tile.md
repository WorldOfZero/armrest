---
title: "Add a tile for the four Shelly blacklight switches"
state: open
resolution:
priority: low
effort: small
tags: [config, hass]
created: 2026-12-28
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

# Add a tile for the four Shelly blacklight switches

## Summary

A room tile that turns the four Shelly blacklight switches on or off together, without touching the activity. Config only: one control with four switch entities in the homelab setup.

## Context

<Give the background that an agent needs to start the work without other help.
Link to design docs and other issues with wikilinks, for example `[[widget-scheduler]]`,
`[[widget-scheduler#Status API]]`, or `[[<issue-name>]]`. Do not use paths.>

## Acceptance criteria

- [ ] The room page shows a blacklights tile that turns all four on or off with one tap
- [ ] The tile shows on when any of the four is on

## Out of scope

Dimming. A tile per switch.

## Notes

<Record progress, findings, and open questions here while the work continues.>

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
