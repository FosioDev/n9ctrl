# CLI Reference

`n9ctrl` is an unofficial Linux CLI/TUI for the AKG N9 Hybrid headphones. Running
`n9ctrl` without arguments opens the full-screen TUI; the commands below provide
scriptable access to the same settings.

> This project is AI-generated and unofficial. See the
> [README](../README.md) for the warning, requirements and installation
> instructions.

## Global behavior

- `n9ctrl` without a subcommand opens the TUI when stdout is a terminal.
- If stdout is not a terminal, `n9ctrl` falls back to `n9ctrl status`.
- `-v` / `--verbose` enables diagnostic logs on stderr.
- Commands exit with status `1` on errors.

## Commands

| Command | Description |
| --- | --- |
| `n9ctrl` | Open the full-screen TUI. |
| `n9ctrl status [--json]` | Show connection state, battery, mode and all settings. |
| `n9ctrl battery` | Show the battery charge in percent. |
| `n9ctrl mode [anc\|ambient\|off]` | Show or change the noise-control mode. |
| `n9ctrl source [bt\|dongle\|aux]` | Show or change the active audio source. |
| `n9ctrl get <key>` | Read one setting. |
| `n9ctrl set <key> <value...> [-y]` | Change one setting. `-y` / `--yes` skips the Hi-Res reboot prompt. |
| `n9ctrl export [file]` | Save settings as JSON. Prints to stdout when no file is given. |
| `n9ctrl import [--dry-run] [--allow-reboot] <file>` | Restore settings from a JSON backup. |
| `n9ctrl completion <shell>` | Generate shell completion for bash, zsh, fish or PowerShell. |
| `n9ctrl --help` | Show command help. |
| `n9ctrl <command> --help` | Show help for one command. |

### Examples

```bash
n9ctrl status
n9ctrl status --json
n9ctrl battery

n9ctrl mode anc
n9ctrl source dongle

n9ctrl get sound_effect
n9ctrl set anc_level 5
n9ctrl set audio3d on movie
n9ctrl set balance on 100
n9ctrl set audio_mode entertainment
n9ctrl set sound_effect bass+
n9ctrl set mic_effect bright
n9ctrl set auto_off on 30

n9ctrl set hires off       # asks for confirmation
n9ctrl set hires off -y    # no confirmation

n9ctrl export backup.json
n9ctrl import --dry-run backup.json
n9ctrl import --allow-reboot backup.json
```

`set` accepts numeric values and the named values shown below. Quoting is only
needed by your shell if a value contains special characters.

## Output formats

Human-readable commands (`get`, `status`, `set` result messages and import
messages) include names for enumerated values:

```text
$ n9ctrl get sound_effect
4 (off/default)

$ n9ctrl get audio_mode
8 (entertainment)

$ n9ctrl get balance
off (100, centre)

$ n9ctrl get auto_off
off (30 min)
```

Machine-readable data keeps the stable numeric keys and values:

- `n9ctrl status --json`
- `n9ctrl export`
- JSON files read by `n9ctrl import`

The CLI keys below are canonical and are used by `get`, `set`, `export`,
`import` and `status --json`. The human-readable `status` output also prints the
CLI key in brackets next to each label.

## TUI labels and CLI keys

The TUI uses friendlier labels. The selected setting and its value picker show
the CLI key in brackets, for example `Call voice [mic_effect]`.

| TUI label | CLI key | What it controls |
| --- | --- | --- |
| Battery | `battery` | Battery charge, read-only |
| Noise mode | `mode` | ANC / Ambient / Off |
| Audio source | `source` | Bluetooth / USB dongle / AUX |
| ANC level | `anc_level` | ANC level, 1–7 |
| Ambient level | `amb_level` | Ambient level, 1–7 |
| Adaptive ANC | `anc_adapt` | Adaptive ANC |
| Auto compensation | `auto_comp` | Fit compensation |
| L/R balance | `balance` | Left/right balance, `on/off` + 84–116 |
| Hi-Res audio | `hires` | Hi-Res audio, restarts the headset |
| Spatial audio | `audio3d` | Spatial sound, `on/off` + music/movie/game |
| Low-volume dynamic EQ | `eq_bass` | Dynamic EQ at low volume |
| Safe sound | `safesound` | Maximum volume limit |
| Sound level optimizer | `limiter` | Call-mode sound level optimizer |
| Audio profile | `audio_mode` | Entertainment (`8`) / Call (`9`) |
| Call sound | `sound_effect` | Call sound profile, `4–7` |
| Call voice | `mic_effect` | Call voice profile, `0–3` |
| Mic gain | `mic_gain` | Microphone gain, read-only |
| Chat optimizer | `chat_opt` | Chat optimization |
| Smart Talk | `smart_talk` | Smart Talk, `on/off` + delay |
| Voice prompts | `voice_prompt` | Spoken notifications |
| Auto power off | `auto_off` | Auto power-off timer, `on/off` + minutes |

## Setting reference

Boolean values accept `on` / `off`, `1` / `0`, and `true` / `false`.

### Status and connection

| CLI key | Access | Values | Notes |
| --- | --- | --- | --- |
| `battery` | read-only | `0–100` (%) | |
| `mode` | read/write | `anc`, `ambient`, `off` | Also available as `n9ctrl mode ...`. |
| `source` | read/write | `0` (Bluetooth), `1` (USB dongle), `2` (AUX) | Also accepts `bt`, `bluetooth`, `dongle`, `usb`, `aux`, `3.5`. Switching to Bluetooth can drop the dongle link. |

### Noise control

| CLI key | Access | Values | Notes |
| --- | --- | --- | --- |
| `anc_level` | read/write | `1–7` | Only when `mode = anc`. |
| `amb_level` | read/write | `1–7` | Only when `mode = ambient`. |
| `anc_adapt` | read/write | `on/off` | Adaptive ANC. |
| `auto_comp` | read/write | `on/off` | Auto compensation for fit. |
| `balance` | read/write | `<on/off> <84–116>` | `100` is centre. |

`anc_level` and `amb_level` use the same protocol command and apply to the
currently active filter. With `mode = off`, neither level is available.

### Audio

| CLI key | Access | Values | Notes |
| --- | --- | --- | --- |
| `hires` | read/write | `on/off` | Restarts the headset. |
| `audio3d` | read/write | `<on/off> <1–3>` | `1` = music, `2` = movie, `3` = game. Named values are accepted. |
| `eq_bass` | read/write | `on/off` | Low-volume dynamic EQ. Not the custom 10-band EQ. |
| `safesound` | read/write | `on/off` | Maximum volume limit. |
| `limiter` | read/write | `on/off` | Sound level optimizer in call mode. |
| `audio_mode` | read/write | `8` = entertainment, `9` = call | Also accepts `entertainment` and `call`. |
| `sound_effect` | read/write | `4` = off/default, `5` = natural, `6` = treble+, `7` = bass+ | Also accepts named values. |

`mic_effect`, `sound_effect` and `audio_mode` share the protocol command
`0x2C82 13 00 <value>`. The firmware selects the setting from the numeric range:
`0–3` for voice, `4–7` for sound, and `8–9` for the audio profile.

The official app hides `audio3d` and `eq_bass` while Hi-Res is enabled. The
headset still accepts these commands.

Changing Hi-Res restarts the headset. `n9ctrl set hires ...` asks for confirmation
by default; use `-y` / `--yes` in scripts.

### Microphone, calls and system

| CLI key | Access | Values | Notes |
| --- | --- | --- | --- |
| `mic_effect` | read/write | `0` = off/default, `1` = natural, `2` = powerful, `3` = bright | Call voice profile. Also accepts named values. |
| `mic_gain` | read-only | integer | Microphone gain. Writes are ignored by the firmware. |
| `chat_opt` | read/write | `on/off` | Chat optimizer. |
| `smart_talk` | read/write | `<on/off> <delay>` | Delay is an integer from `0` to `255`. |
| `voice_prompt` | read/write | `on/off` | Voice prompts. |
| `auto_off` | read/write | `<on/off> <minutes>` | `0–1092` minutes. Written to the protocol as seconds in a `u16`. |

The TUI offers a practical set of presets for `auto_off` and `smart_talk`. The CLI
accepts any value in the documented range.

## Backup and restore

Save the current settings before experimenting:

```bash
n9ctrl export backup.json
```

Preview what an import would change without writing anything:

```bash
n9ctrl import --dry-run backup.json
```

Restore the settings:

```bash
n9ctrl import backup.json
```

Import behavior:

- Settings that already match the backup are skipped.
- `mic_gain` is read-only and is ignored.
- `source` is ignored because switching sources can drop the dongle link.
- `anc_level` and `amb_level` are restored with temporary mode switches, then the
  target `mode` is restored at the end.
- `hires` is applied last and only with `--allow-reboot`, because it restarts the
  headset. Without the flag it is skipped when the current value differs.
- The backup JSON is validated before connecting to the headset.

A backup file has this shape. For brevity, only some settings are shown:

```json
{
  "device": "AKG N9 Hybrid",
  "exported_at": "2026-12-03T17:25:30+03:00",
  "mode": "anc",
  "settings": {
    "amb_level": 7,
    "anc_level": 1,
    "audio_mode": 8,
    "sound_effect": 4,
    "mic_effect": 0,
    "source": 1
  }
}
```

## TUI

The TUI supports the same settings as the CLI:

- `↑` / `↓`, `j` / `k` move between settings.
- `enter` opens a picker with pre-defined values.
- `↑` / `↓` in a picker selects a value; `enter` applies it; `esc` cancels.
- `space` toggles on/off settings.
- `r` refreshes from the headset.
- `e` exports a JSON backup.
- `i` imports a JSON backup.
- `?` shows help.
- `q` or `ctrl+c` quits.

Import in the TUI shows a dry-run preview. `ctrl+r` toggles whether Hi-Res may
restart the headset.

## Shell completion

Cobra provides completion for bash, zsh, fish and PowerShell:

```bash
n9ctrl completion bash
n9ctrl completion zsh
n9ctrl completion fish
n9ctrl completion powershell
```

See the [README](../README.md) for installation examples.

## Troubleshooting

### USB dongle not found

- Make sure the dongle is plugged in.
- Install the udev rule from `udev/70-akg-n9.rules`, reload udev and replug the
  dongle.
- Check the device:

  ```bash
  grep -H HID_ID /sys/class/hidraw/hidraw*/device/uevent | grep -i 0ecb
  ```

### Dongle connected, but the headset did not respond

- Turn the headset on.
- Make sure the headset is connected to its 2.4 GHz dongle, not to Bluetooth.
- Try `n9ctrl status -v` for diagnostic logs.

### Hi-Res changes or import do nothing

Changing Hi-Res restarts the headset. For CLI import, pass `--allow-reboot`. In
the TUI import dialog, enable the allow-reboot toggle with `ctrl+r`.

### Bluetooth source drops the connection

This is expected. Switching `source` to Bluetooth can drop the USB dongle link.
Reconnect the dongle or switch the source back from the headset.

### Custom EQ is not available

N9Ctrl does not implement the custom 10-band equalizer or EQ presets. `eq_bass`
only toggles the low-volume dynamic EQ.
