# Architecture

```
 phone browser                         kaketus (one Go binary)                       kernel / game
┌───────────────┐   WebSocket   ┌───────────┐   ┌───────┐   ┌──────────────┐   ┌──────────────────┐
│ pad web app   │──────────────▶│ transport │──▶│  hub  │──▶│ gamepad      │──▶│ /dev/uinput      │
│ (Svelte)      │◀──────────────│   (ws)    │◀──│       │◀──│ driver       │◀──│ eventN, jsN → SDL│
└───────────────┘  JSON+binary  └───────────┘   └───┬───┘   └──────────────┘   └──────────────────┘
┌───────────────┐   REST + WS   ┌───────────┐       │       ┌──────────────┐
│ admin web app │──────────────▶│ httpapi   │───────┴──────▶│ layout store │  data/layouts/*.json
└───────────────┘               └───────────┘               │ settings     │  data/settings.json
                                                            └──────────────┘
```

| Package               | Role                                                                                       |
| --------------------- | ------------------------------------------------------------------------------------------ |
| `cmd/kaketus`         | Wiring, `serve` and `probe` commands, terminal banner with QR code                         |
| `internal/gamepad`    | Canonical `State`, device `Profile`s (IDs, evdev codes, ranges), `Driver`/`Device` interfaces |
| `internal/gamepad/uinput` | Pure-Go uinput backend (ioctls via `x/sys/unix`), including force-feedback uploads     |
| `internal/gamepad/vigem`  | Pure-Go Windows backend talking to the ViGEmBus driver through `DeviceIoControl`; no cgo or DLL |
| `internal/gamepad/fake`   | In-memory backend for tests and `KAKETUS_DRIVER=fake`                                  |
| `internal/protocol`   | Wire messages shared with `web/src/lib/protocol.ts`                                        |
| `internal/hub`        | Players, slots, reconnect tokens, device lifecycle, input routing, admin actions           |
| `internal/transport`  | The `Conn` interface the hub consumes; `ws/` adapts WebSockets to it                       |
| `internal/layout`     | Layout model, validation, built-ins and the JSON file store                                |
| `internal/httpapi`    | Static files, player WebSocket endpoint, admin REST/WS API, admin access control           |
| `internal/config`     | Environment/`.env` loading and the persisted runtime settings                              |
| `web/`                | Svelte 5 + Vite apps: `index.html` (phone) and `admin.html`, embedded via `go:embed`        |

## Input path

1. The phone tracks every touch with Pointer Events and works out the full
   controller state: a button bitmask, four stick axes and two triggers.
2. On every change it sends an **18-byte binary frame**: kind, flags, a 16-bit
   sequence number, then the state. While anything is held, it resends the same
   state at 20 Hz.
3. The hub drops frames whose sequence number isn't newer than the last one,
   then applies the state to the player's device.
4. The uinput driver diffs the new state against the previous one, using the
   profile's mapping, and writes only the changed `EV_KEY`/`EV_ABS` events plus a
   `SYN_REPORT` in a single `write`.

Because every frame carries the **complete** state, a lost or reordered frame
can't leave a button stuck. The next frame corrects it. Several safety nets
release everything:

- the phone page is hidden (screen locked, app switched);
- the connection drops;
- nothing arrives for 1.5 s while an input is held (the hub's watchdog).

## Players, slots and devices

- A player owns a **slot** (P1–P16) and exactly one virtual device, named
  `Kaketus Player N`.
- On join, the server hands out a random **reconnect token**, which the phone
  keeps in `localStorage`. A reload or network blip reconnects with the token
  inside the grace period (`KAKETUS_RECONNECT_GRACE`). The player keeps the same
  slot and the same device, so the game never notices.
- A layout's `profile` decides the device identity. When a player's effective
  layout changes to a different profile, their device is recreated. *Re-plug in
  slot order* recreates all devices from P1 upwards, so games that number
  controllers by appearance agree with the slots.

## Layouts

A control's `x`/`y` is its **center** as a fraction of the controller area's
width/height. Its `w`/`h` are fractions of the area's **shorter side**, so round
buttons stay round on any screen. Bindings are canonical button names (`a`, `lb`,
`start`, `up`, …), `lt`/`rt` for triggers, and `lstick`/`rstick`/`dpad` for
sticks and d-pads. A d-pad can drive a stick and a stick can drive the d-pad.

Every save bumps the layout's `version`. Players' customizations live in their
browser under `kaketus.custom.<id>@<version>` and reset when the host changes
the layout.

## Remote play (not implemented): how a relay fits

Remote play isn't built, but the design leaves room for it:

- **The hub never sees HTTP.** It serves any `transport.Conn` (read, write,
  close, remote address, kind). A relay would add a new transport: the laptop
  dials *out* to a relay server and gets one `Conn` per remote phone. Nothing in
  the hub, drivers or layouts would change.
- **Auth lives in the protocol.** Joining uses the PIN or reconnect token in
  the `hello` message, not cookies or source IPs, so it works the same through a
  relay. Admin auth is separate and stays local.
- **Input tolerates bad networks.** Full-state frames with sequence numbers
  already tolerate loss and reordering. That matters over the internet, and it
  means an unreliable channel (such as a WebRTC data channel) could carry the
  input path later.
- **The phone app's endpoint is configurable.** It connects to `/ws` on its own
  origin, unless a `?ws=` URL parameter points elsewhere. A relay-hosted copy of
  the app could use that to reach a room on the relay.
- **`PlayerInfo.transport`** already records how each player is connected
  (`lan` today), so the admin page could show remote players differently.

A relay would mostly forward frames between WebSocket pairs, keyed by a room ID
that the laptop registers with a secret.

## Porting to other platforms

`internal/gamepad/uinput` (Linux) and `internal/gamepad/vigem` (Windows) are
the only platform-specific backends; `KAKETUS_DRIVER=auto` picks the one for
the current OS. Each has a stub for other platforms so everything builds
everywhere. ViGEmBus can only emulate an Xbox 360 or DualShock 4 controller, so
the `generic` profile is an Xbox 360 controller on Windows; its report
encoding lives in `vigem/report.go` and is tested on every platform. The
Windows-only bits of `cmd/kaketus` (`console_windows.go`) detect a double-click
launch, open the admin page, and keep the console open on errors.

A macOS backend would need a virtual HID driver. Profiles carry USB IDs that any
backend can reuse.
