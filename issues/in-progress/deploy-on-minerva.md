---
title: "Deploy Armrest on minerva"
state: in-progress
resolution:
priority: high
effort: medium
tags: [deploy]
created: 2026-12-27
closed:
owner: claude
approver:
bookmark: samw/ai/first-slice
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

2026-12-27: The stack is in the homelab repo (services/armrest, issue add-armrest-stack): LAN address 192.168.1.215, MAC 02:52:4f:4f:4e:04, tailnet node armrest with tag:media. The image workflow is .github/workflows/image.yml; the image built and ran the demo in Docker (17 MB). Waits for the repo WorldOfZero/armrest and the first push to main.

2026-12-27: Read the entities of Home Assistant with the entities command. The Shield is media_player.leona_stream_2 and remote.leona_stream (Android TV Remote), with media_player.leona_stream (Cast) for what plays now: added the now_player option. The soundbar has only a Cast entity (ambeo-adapter). Home Assistant has no Xbox console entity and no projector. The Roon zone is Home Audio. The scene is scene.theatre. The setup in homelab has only the Shield, the soundbar volume, Roon and the scene. Tested against the real Home Assistant: the state of the Shield and what plays now are correct.

2026-12-27: First deploy. The first create waited for the approval of the node, and Portainer's Compose then started the container without the setup config (/config/setup.yaml missing). Removing the container and redeploying fixed it. If it happens again, read the setup from an environment variable. Now: hass connected, HTTPS on 443, Roon waits for approval.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
