---
title: "Check the Roon adapter on the real Core"
state: open
resolution:
priority: medium
effort: small
tags: [roon, adapter]
created: 2026-12-27
closed:
owner:
approver:
bookmark:
workspaces: []
metadata: {}
deferred-from: "[[first-slice]]"
parent:
depends-on: []
remote:
---

# Check the Roon adapter on the real Core

## Summary

Check the field names of subscribe_zones, change_volume and mute against the real Core, and measure the latency of play-pause and a volume step.

## Context

The adapter follows node-roon-api-transport, but only a fake Core tested it. The zone is the whole home ([[design-questions#Q8]]).

## Acceptance criteria

- [ ] The now page shows the zone of the whole home with the right title, art, and volume.
- [ ] The note gives the latency of play-pause and of a volume step (median and p95).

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
