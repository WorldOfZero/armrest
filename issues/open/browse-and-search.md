---
title: "Add the browse page for Jellyfin and Roon"
state: open
resolution:
priority: low
effort: large
tags: [web, feature]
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

# Add the browse page for Jellyfin and Roon

## Summary

Search Jellyfin and Roon on the phone and play the result on the right device, faster than typing on the Shield.

## Context

See [[search]] for the draft design, and [[vision#The main screens]] and [[clients#Keyboard input]]. Roon browse and search are in the Roon extension API ([[devices#Roon]]); Jellyfin search is in its REST API, and its Sessions API starts playback on the Shield ([[devices#Jellyfin]]).

## Acceptance criteria

- [ ] A search shows results from both, and one tap plays a result.
- [ ] The page stays inside the size budget of the app.
- [ ] check: `go test ./internal/web -run TestSizeBudget`

## Out of scope

<List related work that this issue does not include. Create a separate issue for each item that someone must do later.>

## Notes

2026-12-27: Design only for now: the draft is design/search.md, with pictures in docs/renders/search-*.png. Do not build search until it is asked for.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
