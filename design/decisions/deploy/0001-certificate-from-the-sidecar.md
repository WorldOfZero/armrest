# 0001: Get the certificate from the Tailscale sidecar

- Status: Accepted
- Date: 2026-12-27
- Version: 0.1.0

## Context

The service worker needs HTTPS, and guests on the LAN must get a valid certificate ([[clients#Network and access]]). The first design joined the tailnet from the server with `tsnet`. On minerva, every stack has a Tailscale sidecar, and its Serve answers only on the tailnet, not on the LAN address.

## Decision

The server gets the certificate of its MagicDNS name from the tailscaled of the sidecar, over the LocalAPI socket in a shared volume (`internal/tlscert`, flag `-https`). It serves HTTPS itself on the tailnet address and on the LAN address. Serve of the sidecar is off. The sidecar sets `TS_PERMIT_CERT_UID` to the user of the image. The plain port serves `/healthz` and sends the rest to HTTPS.

## Alternatives considered

- **tsnet in the server:** a second tailnet node beside the sidecar, about 15 MB more binary, and a second auth key. Rejected.
- **Serve of the sidecar:** does not answer on the LAN, so guests get no HTTPS.
- **A reverse proxy with its own certificate:** one more container, and a second hop on each request.

## Consequences

- The server has no Tailscale code: only an HTTP call on a Unix socket.
- The server needs the sidecar to start. It waits for the certificate, and loads it again every 12 hours.
- Outside minerva, without a sidecar, the server serves plain HTTP.
