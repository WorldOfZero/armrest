---
title: "Deploy Armrest on minerva"
state: open
resolution:
priority: high
effort: medium
tags: [deploy]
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

# Deploy Armrest on minerva

## Summary

Add the Armrest stack to the homelab repo and run it on minerva.

## Context

See [[deploy/README]]. The container joins the macvlan network of Roon with a fixed address and MAC. UniFi needs a local DNS record for the MagicDNS name ([[design-questions#Q13]]).

## Acceptance criteria

- [ ] The homelab repo has a services/armrest stack with the setup file, the state folder, and the Home Assistant token as a Portainer variable.
- [ ] A phone on the LAN opens the remote, and the Roon zone and the Home Assistant devices show as online.
- [ ] The Shield is paired and Roon has approved the extension.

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
