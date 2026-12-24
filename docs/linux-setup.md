# Linux setup

kaketus creates virtual controllers through the kernel's **uinput** interface
(`/dev/uinput`). Creating a device needs write access to that node, and nothing
else: no root, no cgo, no kernel modules beyond `uinput`. Every mainstream
distribution ships `uinput`.

To check whether you're ready, run:

```sh
kaketus probe
```

It creates a pad called *Kaketus Probe*, presses each button in turn and spins
both sticks for 15 seconds. Watch it with `evtest`, `jstest-gtk`, `sdl2-jstest`,
or a game's controller settings.

## Granting access to /dev/uinput

On most systems `/dev/uinput` belongs to `root` with mode `0600`. Pick one of the
following options.

### Option A: udev `uaccess` rule (recommended)

This grants access to whoever is logged in at the computer's local seat, using
systemd-logind ACLs. It's the same mechanism Steam uses for controllers. If
Steam is installed, its rule (`60-steam-input.rules`) has usually done this
already.

```sh
sudo install -m644 deploy/70-kaketus-uinput.rules /etc/udev/rules.d/
sudo install -m644 deploy/kaketus-uinput.conf /etc/modules-load.d/   # load uinput at boot
sudo modprobe uinput
sudo udevadm control --reload-rules
sudo udevadm trigger --name-match=uinput
```

Or simply `make install-udev` from a source checkout.

Verify it:

```sh
getfacl /dev/uinput     # should list user:<you>:rw-
```

`uaccess` needs systemd-logind (or elogind) and a local login session. It
doesn't apply to SSH sessions or headless servers; use option B for those.

### Option B: a dedicated group

```sh
sudo groupadd -f uinput
sudo usermod -aG uinput "$USER"
echo 'KERNEL=="uinput", SUBSYSTEM=="misc", GROUP="uinput", MODE="0660", OPTIONS+="static_node=uinput"' |
  sudo tee /etc/udev/rules.d/70-kaketus-uinput.rules
sudo udevadm control --reload-rules && sudo udevadm trigger --name-match=uinput
```

Log out and back in for the group change to take effect.

### Security note

Write access to `/dev/uinput` lets any program running as that user create
virtual keyboards and mice, and therefore type into other applications. That's
inherent to uinput, and it's the same access Steam's rules grant. If that
matters on a shared machine, prefer option B and only add trusted accounts.

## Firewall

Phones connect to TCP port 8080 (or whatever `KAKETUS_LISTEN` says). If your
distribution runs a firewall, open the port, ideally only for the local network:

```sh
# firewalld (Fedora, openSUSE, RHEL)
sudo firewall-cmd --add-port=8080/tcp                # until reboot
sudo firewall-cmd --permanent --add-port=8080/tcp    # permanently

# ufw (Ubuntu, Mint)
sudo ufw allow from 192.168.0.0/16 to any port 8080 proto tcp

# nftables / iptables: allow inbound tcp dport 8080 from your LAN
```

Many routers' *guest* WiFi networks isolate clients from each other, so phones
on a guest network can't reach your computer.

## Running as a user service

To keep kaketus running in the background, create
`~/.config/systemd/user/kaketus.service`:

```ini
[Unit]
Description=kaketus phone gamepads

[Service]
ExecStart=%h/.local/bin/kaketus
WorkingDirectory=%h/.config/kaketus
Restart=on-failure

[Install]
WantedBy=default.target
```

Put your `.env` in `~/.config/kaketus/`, then run:

```sh
systemctl --user daemon-reload
systemctl --user enable --now kaketus
journalctl --user -u kaketus -f     # see the join URL and PIN
```

## Games and controller detection

- **SDL and Steam games** identify controllers by bus, vendor and product ID. The
  Xbox 360 profile uses the IDs of a wired Xbox 360 pad, so it's mapped
  correctly out of the box.
- **Steam Input** can wrap the virtual pad and expose a second, "Steam Virtual
  Gamepad" copy, so a game may see two controllers per phone. Disable Steam Input
  per game (*Properties → Controller*) if that happens.
- **Player order:** most games number controllers in the order they appeared. If
  players join in a different order than you want, set the slots in the admin
  page and use *Re-plug in slot order*.
- **Wine/Proton** sees the pads through SDL or `winebus`. No extra setup is needed.
- **Rumble:** games' force-feedback effects are forwarded to the phone's vibration
  motor. This works on Android; iOS browsers don't support vibration.
