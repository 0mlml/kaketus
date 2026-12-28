# Windows setup

kaketus runs on 64-bit Windows 10 and 11. Each phone shows up as an Xbox 360
controller (or a DualShock 4, depending on the layout), which every XInput game,
Steam and most emulators understand.

## 1. Install ViGEmBus (one time)

Windows has no built-in way for a program to create game controllers, so
kaketus uses the free [ViGEmBus](https://github.com/nefarius/ViGEmBus) driver.
Many controller tools (DS4Windows, for example) install it as well, so you may
already have it.

1. Download `ViGEmBus_…_x64_x86_arm64.exe` from the
   [ViGEmBus releases page](https://github.com/nefarius/ViGEmBus/releases/latest).
2. Run it and accept the defaults. No restart is needed.

If kaketus starts without it, it tells you so and offers to open the download
page.

> ViGEmBus was retired by its author in 2023: it no longer gets updates, but the
> final release (1.22) is signed and works on current Windows 10 and 11.

## 2. Run kaketus

1. Download `kaketus_…_windows_amd64.zip` from the
   [Releases page](https://github.com/0mlml/kaketus/releases) and extract it
   anywhere, for example to your Desktop.
2. Double-click `kaketus.exe`.
   - **"Windows protected your PC"**: kaketus isn't code-signed. Click
     **More info → Run anyway**.
   - **Windows Defender Firewall** asks whether kaketus may use the network:
     allow it on **Private networks**, otherwise phones can't connect.
3. A console window opens with a QR code, and the admin page opens in your
   browser. Click **Show join screen** and let everyone scan the code.

Closing the console window stops kaketus and unplugs the virtual controllers.

## Checking the controllers

Run `kaketus probe` from a terminal (or press <kbd>Win</kbd>+<kbd>R</kbd>, type
`cmd`, then drag `kaketus.exe` into the window and add ` probe`). It plugs in one
controller and moves every input for 15 seconds. Watch it in
**Set up USB game controllers** (<kbd>Win</kbd>+<kbd>R</kbd>, `joy.cpl`) or your
game's controller settings.

## Configuration

Put a `.env` file next to `kaketus.exe` (copy `.env.example` and remove the `#`
in front of the lines you change). Layouts and settings are saved in
`%LOCALAPPDATA%\kaketus`.

## Troubleshooting

| Problem                                   | Fix                                                                                                                         |
| ----------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| "the ViGEmBus driver is not installed"    | Install ViGEmBus (step 1), then start kaketus again.                                                                        |
| Phones can't open the page                | Allow kaketus in the firewall for private networks, and make sure Windows treats your WiFi as **Private** (Settings → Network & internet → your network). |
| QR code shows the wrong address           | Pick the right one in *Settings → Join address* on the admin page. Virtual adapters (VPNs, WSL, Hyper-V) can be picked up first. |
| The window closes right away              | Run it from `cmd` to see the message, or check that port 8080 isn't used by another program (set `KAKETUS_LISTEN=:8081`). |
| Generic layout                            | ViGEmBus can only emulate Xbox 360 and DualShock 4 controllers, so the generic type appears as an Xbox 360 controller on Windows. |
| DualShock 4 layout not detected by a game | Many Windows games only read XInput. Use the Xbox 360 type, or Steam Input, which understands DualShock 4.                 |
