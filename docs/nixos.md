# NixOS

## Access to /dev/uinput

Choose one option in your NixOS configuration, then `nixos-rebuild switch`.

**Logged-in user via `uaccess`** (matches the generic Linux instructions):

```nix
{
  boot.kernelModules = [ "uinput" ];
  services.udev.extraRules = ''
    KERNEL=="uinput", SUBSYSTEM=="misc", OPTIONS+="static_node=uinput", TAG+="uaccess"
  '';
}
```

**Group-based**, using the built-in NixOS option:

```nix
{
  hardware.uinput.enable = true;              # loads uinput, creates the "uinput" group
  users.users.<your-user>.extraGroups = [ "uinput" ];
}
```

If you already have `programs.steam.enable = true;` (or
`hardware.steam-hardware.enable = true;`), Steam's udev rules usually grant
`uaccess` on `/dev/uinput` already. Run `kaketus probe` to check.

## Firewall

The NixOS firewall is on by default. Open the port phones connect to:

```nix
{
  networking.firewall.allowedTCPPorts = [ 8080 ];
}
```

To limit it to one network interface (for example your WiFi), use
`networking.firewall.interfaces.<name>.allowedTCPPorts` instead.

## Development shell

The repository has a flake with everything needed to build and hack on
kaketus: Go, Bun, Node (svelte-check's TypeScript 7 content mapper runs on it),
golangci-lint, pre-commit and evtest.

```sh
nix develop      # or `direnv allow` with `use flake` in .envrc
make
./bin/kaketus
```

Entering the shell installs the pre-commit hook if it isn't installed yet.

## Running the release binary

Release binaries are statically linked (`CGO_ENABLED=0`), so they run on NixOS
as is.

## Running as a user service

```nix
{
  systemd.user.services.kaketus = {
    description = "kaketus phone gamepads";
    wantedBy = [ "default.target" ];
    serviceConfig = {
      ExecStart = "/home/<your-user>/.local/bin/kaketus";
      Restart = "on-failure";
    };
    environment = {
      KAKETUS_LISTEN = ":8080";
      # KAKETUS_PIN = "1234";
    };
  };
}
```
