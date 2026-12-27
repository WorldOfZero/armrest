# 0002: Build the first slice before the spikes close

- Status: Accepted
- Date: 2026-12-27
- Issue: [[first-slice]]

## Context

The design is complete enough for a first slice, and the human asked to build it. The spikes need the real devices on the home network, and they can run when the code exists.

## Decision

Build the first slice now ([[first-slice]]): the Go server, the web app, a demo mode with fake devices, and the Home Assistant adapter. Each device sits behind the adapter interface, so the spikes can swap the adapter of a device without a change to the app. The spikes stay open and use the slice to measure.

## Alternatives considered

- Wait for the spikes. Rejected: the spikes are faster with the server in place, and the UI needs real feedback early.

## Consequences

- Supersedes [[0001-design-before-code]].
- The demo mode is the test bed for the UI and for the renders.
