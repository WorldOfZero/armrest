# Design questions

The open questions of the design. Each has an id, where it was asked, and a proposed answer. A human closes a question with a reply such as "Q3 yes". Then the answer goes into the design, and a decision record when it is a decision.

## Open

### Q4

Is "Armrest" a good name?

- Asked in: [[README]]
- Proposed: yes.

### Q5

Where does the server run?

- Asked in: [[clients#Network and access]]
- Proposed: a Docker stack on the home server, in the homelab repo, on the macvlan network of Roon (for a LAN address) and on the tailnet.

### Q7

Is there only one media room, or must the remote support more rooms (and more Roon zones)?

- Asked in: [[vision#Not goals for the first version]]
- Proposed: design the setup file with rooms, but build and test one room.

### Q8

Which Roon zones and which Home Assistant scenes belong on the remote?

- Asked in: [[vision#What it controls]]
- Proposed: the zone of the media room and the Bluesound zones; scenes chosen in the setup file.

## Answered

### Q1

The display is a projector, and the audio goes to the soundbar with eARC. The projector brand is still open: [[#Q9]]. (2026-12-27)

### Q2

There is no IR blaster. Follow-up: [[#Q10]]. (2026-12-27)

### Q3

Guests on the local network must have access, with no account. Follow-up: [[#Q11]]. (2026-12-27)

### Q9

The projector is an Epson EH-QS100B. The Shield and the Xbox connect to the HDMI inputs of the AMBEO soundbar, and the projector turns on through CEC over eARC. See [[devices#The room]] and [[devices#Projector]]. (2026-12-27)

### Q10

Yes, an ESP32 board for Bluetooth and IR is allowed. Use other protocols than IR where possible, because IR needs line of sight and can be disturbed. Recorded in [[0002-avoid-ir]]. (2026-12-27)

### Q11

Use the MagicDNS name of the server on the tailnet (`<name>.<tailnet>.ts.net`), with its Tailscale certificate, and no public DNS name. (2026-12-27)

Consequence: only the tailnet resolves a MagicDNS name, so a guest phone cannot find it. The proposal is a local DNS record in the router for that name, with the LAN address of the server ([[#Q13]]). The certificate is valid for the name, whatever address it points to. See [[clients#Network and access]].

### Q12

The soundbar has a free HDMI input. The concern: an ESP32 on an HDMI port may break eARC. (2026-12-27)

Analysis: eARC audio runs on the output port of the soundbar (the HEAC pins), and the bridge connects only to the CEC pin and ground of an input. So the bridge cannot touch the audio path. But CEC is one shared wire across every HDMI port, and the projector turns on through CEC. A bridge that holds the wire low, or that sends bad messages, can stop all CEC, and then the projector does not turn on. That is the real risk. [[spike-xbox-control]] tests it before the bridge stays in the room, and [[devices#The room bridge]] lists the protections.

### Q13

Yes: a local DNS record in UniFi for the MagicDNS name of the server, with its LAN address. (2026-12-27)

### Q6

Draft C, the hybrid. The goal is speed. Recorded in [[0001-hybrid-server]]. (2026-12-27)
