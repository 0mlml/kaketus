# kaketus

**Turn your friends' phones into game controllers.**

kaketus runs on the Linux or Windows computer your game runs on. Everyone scans a QR code,
gets a touch gamepad in their phone's browser, and the game sees a normal
controller for each player. You don't need an app or an account, and it runs
without root or administrator rights.

- **Real controllers for the game.** Each phone becomes its own virtual Xbox 360,
  DualShock 4 or generic gamepad (via `uinput` on Linux, ViGEmBus on Windows),
  so it works with Steam, Proton/Wine, SDL, XInput and native games, including
  rumble.
- **Layouts per game.** Pick the controls a game needs from the admin page: a full
  controller, a stick and two buttons, a d-pad, or one giant buzzer. You can also
  build your own in the drag-and-drop editor.
- **Players can tweak.** If a layout allows it, players can move, resize and hide
  controls on their own phone.
- **Low friction.** Scan, type a name, play. Reloading or a WiFi hiccup reconnects
  to the same player slot.
- **Optional fullscreen app.** Works as an installable PWA over HTTPS for regulars.

<p align="center">
  <img src="docs/images/controller.png" alt="The phone controller with the full layout" width="720">
</p>

| Join screen for the TV | Live player view |
| --- | --- |
| ![Join screen with QR code and PIN](docs/images/join-screen.png) | ![Admin players page with live input](docs/images/admin-players.png) |

## Quick start

> **On Windows?** Follow [docs/windows-setup.md](docs/windows-setup.md): install
> the ViGEmBus driver once, then double-click `kaketus.exe`.

The steps below are for Linux.

1. **Get kaketus.** Download a release from the
   [Releases page](https://github.com/0mlml/kaketus/releases), or
   [build from source](#building-from-source).

2. **Allow access to `/dev/uinput` (one time).** If Steam is installed, this is
   usually done already. Check by running:

   ```sh
   ./kaketus probe
   ```

   If it reports a permission problem, install the included udev rule. It needs
   sudo once; after that, kaketus itself never needs root:

   ```sh
   sudo install -m644 deploy/70-kaketus-uinput.rules /etc/udev/rules.d/
   sudo install -m644 deploy/kaketus-uinput.conf /etc/modules-load.d/
   sudo modprobe uinput
   sudo udevadm control --reload-rules && sudo udevadm trigger --name-match=uinput
   ```

   On **NixOS**, see [docs/nixos.md](docs/nixos.md) instead.
   [docs/linux-setup.md](docs/linux-setup.md) explains the details and other options.

3. **Run it:**

   ```sh
   ./kaketus
   ```

   It prints a QR code, the join address and PIN, and the admin URL. If phones
   can't connect, open TCP port 8080 in your firewall (see
   [Firewall](docs/linux-setup.md#firewall)).

4. **Open the admin page** at <http://localhost:8080/admin> on the computer, click
   **Show join screen**, and put it on the TV. Players scan the QR code and they're
   in.

## How to use it

### Players

- Scan the QR code, or open the address and type the PIN.
- **☰ menu** (top center): fullscreen, customize layout, vibration, rename, leave.
- Turn the phone sideways for landscape layouts. **Fullscreen** hides the browser
  bars on Android. On iPhone, use *Add to Home Screen* (this needs HTTPS, see
  [docs/https.md](docs/https.md)).
- Locking the phone releases all buttons. Unlocking it reconnects you to the same
  player slot.

### Host (admin page)

- **Players:** live view of every controller's input. You can rename and kick
  players, move them between slots, give one player a different layout, lock
  joining, and *re-plug in slot order*. That last one recreates the virtual
  controllers in order, so the game's player 1/2/3 matches kaketus' P1/P2/P3.
- **Layouts:** pick the active layout, or duplicate a built-in one and edit it.

  ![Layouts page](docs/images/admin-layouts.png)

  Each layout sets which **controller type** the game sees:

  | Type           | Use it for                                                                  |
  | -------------- | --------------------------------------------------------------------------- |
  | Xbox 360       | Almost everything (default). Recognized by SDL, Steam and Proton.           |
  | DualShock 4    | PlayStation button prompts in games that support them.                      |
  | Generic        | Games that treat Xbox controllers specially.                                |

  Changing the controller type of a layout in use makes the game see those
  controllers unplug and plug back in.

- **Settings:** PIN, maximum players, and which network address phones are told
  to use.

The admin page is only reachable from the computer running kaketus by default.
To manage it from your phone, set `KAKETUS_ADMIN_PASSWORD` and
`KAKETUS_ADMIN_LOCAL_ONLY=false`.

## Configuration

Settings come from environment variables, or a `.env` file in the working
directory or next to the executable (`kaketus -env path/to/file` to use
another). Copy
[`.env.example`](.env.example) for the full list. The common ones:

| Variable                   | Default                   | Meaning                                              |
| -------------------------- | ------------------------- | ---------------------------------------------------- |
| `KAKETUS_LISTEN`           | `:8080`                   | Listen address                                       |
| `KAKETUS_DATA_DIR`         | `~/.local/share/kaketus`  | Saved layouts and settings (`%LOCALAPPDATA%\kaketus` on Windows) |
| `KAKETUS_PUBLIC_URL`       | auto-detected             | Address in the QR code                               |
| `KAKETUS_PIN`              | random, saved             | Fix the join PIN                                     |
| `KAKETUS_MAX_PLAYERS`      | 8 (admin page)            | Fix the player limit (1–16)                          |
| `KAKETUS_ADMIN_PASSWORD`   | none                      | Allow the admin page from other devices              |
| `KAKETUS_ADMIN_LOCAL_ONLY` | `true`                    | Admin page only from this computer                   |
| `KAKETUS_RECONNECT_GRACE`  | `60s`                     | How long a dropped phone keeps its slot              |
| `KAKETUS_TLS_CERT/KEY`     | none                      | Serve HTTPS (PWA install, wake lock)                 |
| `KAKETUS_DRIVER`           | `auto`                    | `uinput`, `vigem`, or `fake` to test without devices |

Anything you change in the admin page is saved to `settings.json` in the data
directory. Values fixed by environment variables show as read-only there.

## Troubleshooting

| Problem                                         | Fix                                                                                                                       |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `no write access to /dev/uinput`                | Install the udev rule (step 2), then log out and in again if it still fails.                                              |
| Phones can't open the page                      | Same WiFi? Open port 8080 in the firewall. Guest networks often block devices from talking to each other.                 |
| QR code shows the wrong address                 | Pick the right one in *Settings → Join address*, or set `KAKETUS_PUBLIC_URL`.                                             |
| Game sees no controllers                        | Run `kaketus probe` and check with `evtest` or Steam's controller settings. Some games only detect controllers at startup. |
| Two controllers per phone in a Steam game       | Steam Input is wrapping the virtual pad. Disable Steam Input for that game, or turn off "Xbox Extended Feature Support".   |
| Player numbers in the game don't match          | *Players → Re-plug in slot order.*                                                                                        |
| Buttons feel laggy                              | Check the ms indicator on the phone. 5 GHz WiFi helps; avoid VPNs on the phones.                                          |

## Building from source

You need [Go](https://go.dev) (see `go.mod` for the version) and
[Bun](https://bun.sh). Nix users can run `nix develop` instead.

```sh
git clone https://github.com/0mlml/kaketus
cd kaketus
make            # builds web/dist and bin/kaketus (a single static binary)
./bin/kaketus
make build-windows   # cross-compiles bin/kaketus.exe
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the development workflow, tests and
pre-commit hooks.

## How it works

The Go server creates one virtual controller per phone (through `uinput` on
Linux, ViGEmBus on Windows) and serves the web apps,
which are embedded in the binary. Phones talk to it over a WebSocket and send
the full controller state in an 18-byte binary frame on every change, plus 20
times a second while something is held. See
[docs/architecture.md](docs/architecture.md) for the design, including how a
relay for remote play would fit in later.

## License

[GPL-3.0](LICENSE)
