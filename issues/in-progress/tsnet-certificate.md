---
title: "Serve HTTPS with the Tailscale certificate"
state: in-progress
resolution:
priority: high
effort: medium
tags: [server]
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

# Serve HTTPS with the Tailscale certificate

## Summary

Serve the MagicDNS certificate on the tailnet and on the LAN address, so the service worker works. The certificate comes from the Tailscale sidecar ([[0001-certificate-from-the-sidecar]]).

## Context

See [[clients#Network and access]] and [[design-questions#Q11]]. Without HTTPS, the app does not open from the cache.

## Acceptance criteria

- [x] The server has a -https flag that gets the certificate from tailscaled and serves TLS with GetCertificate.
  check: `go test ./internal/tlscert ./cmd/armrest`
- [ ] A phone on the LAN without the tailnet opens https://<name>.<tailnet>.ts.net through the local DNS record.

## Out of scope

<List related work that this issue does not include. Create a separate issue for each item that someone must do later.>

## Notes

- 2026-12-27: Changed from tsnet to the LocalAPI socket of the sidecar, because every stack on minerva has a sidecar ([[0001-certificate-from-the-sidecar]]). Built `internal/tlscert`, tested against a fake tailscaled. Not tested against a real tailscaled: the permission of TS_PERMIT_CERT_UID is to verify at the first deploy.

2026-12-27: Verified on minerva: the server got the certificate of armrest.comet-stork.ts.net from the real tailscaled as user 65532 (TS_PERMIT_CERT_UID), and serves HTTPS on 443.

## Resolution

<Complete this section when you close the issue.
- Completed: tell what was done. Link to the changelog version and the decision records, for example `[[0.0.5]]`.
- Abandoned: tell why the work stopped. Link to the issue or decision that replaces it, if one exists.>

## Checks

<Scripts for the acceptance criteria that need more than one line. A criterion names a script with `check: [[#<script-name>]]`.
Give each script a heading "### <script-name>" in kebab-case, and one fenced code block below it, with the language sh, bash, nu, or python.>
