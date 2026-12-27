# 0001: A hybrid server, with speed first

- Status: Accepted
- Date: 2026-12-27
- Issue: [[design-phase]]

## Context

[[architecture-options]] compares three drafts: Home Assistant only (A), direct protocols (B), and a hybrid server (C). The main goal of Armrest is speed: a press must act as close to instantly as possible.

## Decision

Draft C. A Go server sits between the phones and the devices. Every device is behind one adapter interface. Home Assistant is the adapter for devices where it is fast enough and for the devices that are not on the fast path (lights, scenes, slow state such as the current Xbox game). Roon and Jellyfin are direct.

Because speed is the goal, a device on the fast path (D-pad, volume, play and pause, text input) gets a direct adapter when a direct path is faster than Home Assistant, even if Home Assistant meets the budget. The NVIDIA Shield gets a direct adapter from the start ([[devices#NVIDIA Shield]]).

## Alternatives considered

- A, Home Assistant only. Rejected: no true hold, slow library search, weak activities, a full Home Assistant token on each phone.
- B, direct for everything. Rejected: lights and scenes gain nothing from a direct path, and Home Assistant already maintains those integrations.

## Consequences

- The server owns activities, the setup file, and the state stream to the phones.
- [[spike-ha-latency]] still measures the Home Assistant path, to choose the adapter of the soundbar.
- The server works without Home Assistant for the Shield, Roon, and Jellyfin.
