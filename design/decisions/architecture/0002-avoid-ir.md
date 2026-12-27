# 0002: Use IR only when no other path exists

- Status: Accepted
- Date: 2026-12-27
- Issue: [[design-phase]]

## Context

IR needs line of sight from the emitter to the device. People, furniture, and sunlight can block or disturb it. IR also gives no state, so Armrest can only assume what happened. The room bridge ([[devices#The room bridge]]) can do IR, Bluetooth LE, and HDMI-CEC.

## Decision

For each device, use a path in this order: a local network API, Bluetooth LE or HDMI-CEC, the cloud, and IR last. IR is a fallback, never the main path.

## Alternatives considered

- IR for the Xbox, because it is simple and the Xbox Media Remote uses it. Rejected: CEC is also local, needs no line of sight, and can give a true hold.

## Consequences

- The Xbox uses CEC through the bridge ([[devices#Xbox]]), so the bridge needs an HDMI connection to the soundbar ([[design-questions#Q12]]).
- An IR LED on the bridge is optional.
