# Activities

Status: Draft. Issue: [[design-phase]].

An activity is a target state for the room, not a list of presses. This is the fix for activities that break.

## Why macros break

A universal remote plays a list of presses, such as "projector power, wait 5 s, input 2". If the projector was already on, "power" turns it off. If the projector is slow to warm up, "input 2" is lost. The remote cannot see that it failed, so it cannot fix it.

## Target state

```yaml
activities:
  watch-shield:
    label: Watch Shield
    target:
      soundbar: { power: on, input: hdmi1 }   # the soundbar switches the sources
      projector: { power: on }                # turns on by CEC over eARC
      shield: { power: on }
      xbox: { power: off }
    pad: shield            # the device the Pad screen controls
    volume: soundbar        # the device the volume buttons control
    now-playing: [jellyfin, shield]
    scene: scene.movie      # optional
```

## The reconciler

When a person starts an activity, the server does this for each device, in parallel where it can:

1. Read the observed state.
2. If the state is already the target, do nothing. It never sends a toggle.
3. Send the command for the difference.
4. Watch the state until it matches, or until a time limit for that device.
5. If it does not match, send again, up to a limit. Then show an error for that device.

Some steps have an order. For example, the soundbar must be on before its input changes. The setup lists these orders as `after:`, and the server waits for them.

A device with an assumed state (IR) gets one command, and the phone shows it as "sent, not confirmed".

```mermaid
sequenceDiagram
  participant P as Phone
  participant S as Server
  participant PJ as Projector
  participant SB as Soundbar
  P->>S: start watch-shield
  S-->>P: progress: projector, soundbar, shield pending
  par
    S->>SB: power on
    SB-->>S: on
    S->>SB: input hdmi1
    SB-->>S: input hdmi1
  and
    Note over PJ: turns on by CEC from the soundbar
    PJ-->>S: warming, then on
    Note over S,PJ: if still off after the time limit, send power on
  end
  S-->>P: progress: all done
```

## On the phone

- Each device shows its own line during an activity: done, waiting, sent (assumed), or failed with a **Retry**.
- A **Fix** button on the Now screen runs the reconciler again for the active activity. It is safe, because it sends only the differences.
- If a person changes a device by hand (for example, with the remote of the projector), the observed state changes. The Now screen shows that the room no longer matches the activity, and **Fix** brings it back.

## Off

`off` is an activity like the others: every device has `power: off`, and the scene changes.
