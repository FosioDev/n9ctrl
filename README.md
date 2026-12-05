> [!WARNING]
> **AI-Generated Code**
>
> This repository was generated with the **pi agent harness** using model
> **`deepseek-v4.1-flash-1017`**. No human has read or written this code. Only
> part of the functionality was tested manually. Use at your own risk.

# N9Ctrl

**Control the AKG N9 Hybrid headphones from Linux through the 2.4 GHz USB dongle.**

N9Ctrl is a small Linux CLI/TUI that talks directly to the AKG N9 Hybrid USB
dongle through `/dev/hidraw*`. It is written in Go and does not use hidapi or
cgo.

The official AKG app is phone-only. N9Ctrl lets you inspect and change headset
settings from a Linux terminal without pairing the headset to a phone.

> **Unofficial project.** Not affiliated with, endorsed by, or supported by AKG
> or HARMAN. "AKG" and "N9 Hybrid" are trademarks of their owners and are used
> only to describe compatibility. Use at your own risk.

> **Work in progress.** The protocol was reverse-engineered from observations on
> a single unit (dongle VID `0x0ECB`, PID `0x20D9`). Firmware updates may change
> behavior. See [docs/PROTOCOL.md](docs/PROTOCOL.md) for the protocol notes.

## Features

- Full-screen TUI with live state, keyboard navigation and value pickers.
- Scriptable CLI for individual settings and JSON backup/restore.
- Noise control: ANC, Ambient and Off, with ANC and ambient levels.
- Adaptive ANC and auto compensation.
- L/R balance.
- Hi-Res audio, spatial sound, low-volume dynamic EQ and safe sound.
- Call settings: audio profile, call sound, call voice, chat optimizer and sound
  level optimizer.
- System settings: auto power-off, voice prompts, Smart Talk and battery status.
- The TUI picks up changes made with the headset buttons or the phone app
  within seconds.
- Shell completion for bash, zsh and fish.

`eq_bass` is the **low-volume dynamic EQ** toggle. It is not the custom 10-band
equalizer; custom EQ is not supported.

The optional desktop auto-pause service pauses music when you take off the
headphones and resumes it when you put them back on. See [Auto-pause](#auto-pause).

## Requirements

- Linux kernel 5.11 or newer for `HIDIOCGINPUT`.
- AKG N9 Hybrid and its 2.4 GHz USB dongle. The headset must be connected to the
  dongle.
- Read/write access to the dongle's `/dev/hidraw*` device.
- Go 1.27+ to build from source.

## udev rules

To access the dongle without root, install the provided udev rule:

```bash
sudo cp ./udev/70-akg-n9.rules /etc/udev/rules.d/
sudo udevadm control --reload-rules
sudo udevadm trigger
```

Then unplug and replug the dongle.

The NixOS module below installs this rule automatically.

## Installation

### NixOS / Nix flakes

Add the flake as an input in your system `flake.nix`:

```nix
n9ctrl = {
  url = "github:fosiodev/n9ctrl";
  inputs.nixpkgs.follows = "nixpkgs";
};
```

> The flake builds with `go_1_27`. If your system nixpkgs does not provide it,
> omit `inputs.nixpkgs.follows` so the flake uses its pinned nixpkgs.

#### NixOS module (recommended)

The module installs the package and the udev rule when enabled:

```nix
{
  imports = [ inputs.n9ctrl.nixosModules.default ];

  hardware.n9ctrl.enable = true;
}
```

You can override the package if needed:

```nix
hardware.n9ctrl.package = inputs.n9ctrl.packages.${pkgs.stdenv.hostPlatform.system}.default;
```

Then apply the system configuration:

```bash
sudo nixos-rebuild switch
```

#### Package only

```nix
environment.systemPackages = [
  inputs.n9ctrl.packages.${pkgs.stdenv.hostPlatform.system}.default
];
```

If you install only the package, add the udev rule from
[`udev/70-akg-n9.rules`](udev/70-akg-n9.rules) manually and replug the dongle.

### Manual build

Requirements: Go 1.27+ and Linux kernel 5.11+.

```bash
git clone https://github.com/fosiodev/n9ctrl.git
cd n9ctrl
go build -o n9ctrl ./cmd/n9ctrl
sudo install -Dm755 n9ctrl /usr/local/bin/n9ctrl
```

Then install the udev rule from [`udev/70-akg-n9.rules`](udev/70-akg-n9.rules)
and replug the dongle.

## Usage

### Auto-pause

Play audio through the N9 Hybrid USB dongle with an MPRIS-compatible player.
The listener pauses players that are playing when you remove the headphones.
When you put them back on, it resumes only those same players if they are still
paused on the same track. A player that was already paused stays paused.
Voice prompts can be off.

Install this build of `n9ctrl` first. The listener also needs Python 3 and
`dbus-python` (`python3-dbus` on Ubuntu/Debian). To try it from a terminal in
your desktop session:

```bash
n9ctrl auto-pause run
```

Press Ctrl+C to stop the foreground listener. For automatic start at graphical
login on a systemd desktop, install the provided user unit from this checkout:

```bash
install -Dm644 desktop/n9ctrl-wear.service ~/.config/systemd/user/n9ctrl-wear.service
systemctl --user daemon-reload
```

Open `n9ctrl` and select **System → Auto-pause and resume**. Press **Space**
to toggle it, or press **Enter** to choose **On** or **Off**. Turning it on
starts the listener immediately and at future logins. You can also use
`n9ctrl auto-pause on` and `n9ctrl auto-pause status` from the command line.

The unit looks for `n9ctrl` in `~/.local/bin`, `/usr/local/bin`, or the system
path specified in the unit. Use `n9ctrl auto-pause off` to stop it and disable
autostart. To see the wear events and player actions, run
`journalctl --user -u n9ctrl-wear.service -f -o cat`.

The two USB reports were verified on one N9 Hybrid with noise control off.
Other firmware versions and noise modes still need confirmation. See the
[USB observations](docs/PROTOCOL.md#n9-hybrid-wear-notifications-over-the-usb-dongle).

### TUI

Run `n9ctrl` with no arguments in a terminal to open the full-screen TUI. When
stdout is not a terminal, `n9ctrl` falls back to `n9ctrl status`.

<p align="center">
  <img src="assets/main.png" alt="N9Ctrl main TUI view" width="48%">
  <img src="assets/choose.png" alt="N9Ctrl value picker" width="48%">
</p>

<p align="center"><sub>Main view and value picker</sub></p>

| Key | Action |
| --- | --- |
| `↑` / `↓`, `j` / `k` | Move between settings |
| `enter` | Open the value picker for the selected setting |
| `↑` / `↓` in a picker | Select a value |
| `enter` in a picker | Apply the selected value |
| `esc` | Close a picker or dialog |
| `space` | Toggle an on/off setting |
| `r` | Refresh from the headset |
| `e` | Export a JSON backup |
| `i` | Import a JSON backup |
| `?` | Show help |
| `q`, `ctrl+c` | Quit |

TUI labels are friendlier than the stable CLI keys. The selected setting and its
picker show the CLI key in brackets. The full mapping is in
[docs/CLI.md](docs/CLI.md).

Import shows a dry-run preview first. `ctrl+r` toggles whether Hi-Res audio may
restart the headset.

### CLI

```bash
n9ctrl status
n9ctrl battery
n9ctrl mode anc
n9ctrl source dongle
n9ctrl get sound_effect
n9ctrl set anc_level 5
n9ctrl set audio3d on movie
n9ctrl set balance on 100
n9ctrl set audio_mode entertainment
n9ctrl set auto_off on 30
n9ctrl export backup.json
n9ctrl import --dry-run backup.json
n9ctrl import --allow-reboot backup.json
```

`get` and `status` show human-readable values such as `4 (off/default)`,
`8 (entertainment)`, `on (100, centre)` and `off (30 min)`. Machine-readable
JSON is available with `n9ctrl status --json`; `export`, `import` and
`status --json` use the stable numeric keys and values.

See the full [CLI reference](docs/CLI.md) for all commands, keys, ranges and
import behavior.

### Shell completion

Cobra generates completion scripts for bash, zsh and fish:

```bash
# bash
n9ctrl completion bash > ~/.local/share/bash-completion/completions/n9ctrl

# zsh (adjust the path for your setup)
n9ctrl completion zsh > /usr/share/zsh/site-functions/_n9ctrl

# fish
n9ctrl completion fish > ~/.config/fish/completions/n9ctrl.fish

# temporary zsh test
source <(n9ctrl completion zsh)
```

Completion covers commands, setting keys, modes, sources and value ranges.

## Development

```bash
nix develop
go test ./...
go run ./cmd/n9ctrl
```

The flake devshell contains Go 1.27, `gopls`, `gotools` and `golangci-lint`.
The package can be built directly with:

```bash
nix build .#n9ctrl
```

## How it works

The dongle exposes a vendor HID channel that carries Airoha **RACE** commands to
the headset. The commands used by N9Ctrl are documented in
[docs/PROTOCOL.md](docs/PROTOCOL.md).

## Safety

The protocol commands used by N9Ctrl are based on notes obtained by setting a
value, reading it back and restoring it. N9Ctrl does **not** touch pairing,
factory reset, firmware updates, gesture mapping or custom EQ, because those
write to the headset's non-volatile memory.

Changing Hi-Res audio restarts the headset. Switching the audio source to
Bluetooth can drop the USB dongle link.

Back up your settings before experimenting:

```bash
n9ctrl export backup.json
n9ctrl import --dry-run backup.json
```

## Not supported

- Custom 10-band EQ and EQ presets.
- Left-button gesture customization.
- Charging while listening. The headset disables audio while charging; this is a
  firmware decision and is not controllable over the dongle.
- Bluetooth-only features of the official app, such as auto play/pause and Smart
  Audio & Video.

## License

[MIT](LICENSE).
