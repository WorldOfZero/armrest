---
title: "Serve HTTPS with the Tailscale certificate"
state: open
resolution:
priority: high
effort: medium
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

# Serve HTTPS with the Tailscale certificate

## Summary

Join the tailnet with tsnet and serve the MagicDNS certificate on the tailnet and on the LAN address, so the service worker works.

## Context

See [[clients#Network and access]] and [[design-questions#Q11]]. Without HTTPS, the app does not open from the cache.

## Acceptance criteria

- [ ] The server has a -tsnet flag that joins the tailnet and serves TLS with GetCertificate on both listeners.
  check: `go test ./internal/server -run TestTLS`
- [ ] A phone on the LAN without the tailnet opens https://<name>.<tailnet>.ts.net through the local DNS record.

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
