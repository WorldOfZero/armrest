---
title: "Reload the setup file when it changes"
state: open
resolution:
priority: medium
effort: small
tags: [server]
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

# Reload the setup file when it changes

## Summary

Read the setup file again when it changes, without a restart, as [[vision#The problems to fix]] asks.

## Context

Keep the devices whose setup did not change, so their connections stay open. Show an error on the phones if the new file is not valid, and keep the old setup.

## Acceptance criteria

- [ ] A changed file takes effect in less than 2 s, and a file that is not valid keeps the old setup.
  check: `go test ./cmd/armrest ./internal/room -run TestReload`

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
