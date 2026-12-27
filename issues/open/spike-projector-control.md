---
title: "Read the state of the Epson projector"
state: open
resolution:
priority: medium
effort: small
tags: [spike, projector]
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

# Read the state of the Epson projector

## Summary

Read the power, warm-up, and errors of the Epson EH-QS100B on the LAN, and check that CEC over eARC turns it on.

## Context

The projector turns on through CEC over eARC when the soundbar turns on ([[devices#Projector]]). Armrest must observe that, not assume it. The projector supports ESC/VP21 over the network and PJLink Class 2. Network control must be turned on in the Projector Control menu.

## Acceptance criteria

- [ ] The note says if the Home Assistant Epson integration (or ESC/VP21 over TCP) reports power, warm-up, and cool-down, and how fast a change shows.
- [ ] The note gives the time from soundbar power on to projector power on through CEC, over 5 tries.
- [ ] The note says if power on through the network works when CEC did not turn the projector on.
- [ ] A decision record in design/decisions/projector/ chooses the adapter.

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
