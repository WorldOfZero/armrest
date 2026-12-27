# 0001: Design before code

- Status: Superseded by [[0002-build-the-first-slice]]
- Date: 2026-12-27
- Issue: [[design-phase]]

## Context

Armrest replaces a universal remote that is slow and breaks. The path to some devices (Xbox, TV) is not known, and the latency of the Home Assistant path is not measured.

## Decision

The first phase is design and measurement: [[vision]], [[architecture-options]], [[devices]], [[activities]], [[clients]], and the spikes. Product code starts when [[design-phase]] closes. Spike code that measures latency is allowed.

## Alternatives considered

- Prototype at once. Rejected: the choice between Home Assistant and direct protocols changes the shape of the server.

## Consequences

- `scripts/check.sh` checks only documents and issues until code exists.
