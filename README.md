# lumadeck-screen

The screen side of lumadeck: what is shown on a 240x240 ST7789 SPI panel. The first view shows what [lumadeck-hifi](https://github.com/atamanahmet/lumadeck-hifi) is playing, as a plain client of the player socket, protocol version 1 (`docs/protocol.md` in that repo, no tag yet). It can also play GIF animations, with or without the player. No buttons.

## Status

Written in Go. Tested on a PC with fakes. Never run on a Pi or a real panel. The panel setup commands are written from memory.

## On the Pi

SPI must be on (`sudo raspi-config`). The user needs the `spi` and `gpio` groups.

Build on the PC in PowerShell, then copy the binary and the service file:

    $env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="6"; $env:CGO_ENABLED="0"
    go build -ldflags "-s -w" -o bin/lumadeck-screen ./cmd/lumadeck-screen
    go build -ldflags "-s -w" -o bin/lumadeck-screenctl ./cmd/lumadeck-screenctl
    scp bin/lumadeck-screen bin/lumadeck-screenctl scripts/lumadeck-screen.service user@host:~/

On the Pi run `chmod +x ~/lumadeck-screen ~/lumadeck-screenctl`. `sudo apt install fonts-dejavu-core` is optional, a built-in font is used without it.

Create `~/.config/lumadeck/screen.json` with the pins of your wiring (BCM numbers):

    {"dc_pin": <n>, "reset_pin": <n>, "backlight_pin": <n>}

Wiring:

- Wire with the power off.
- GPIO pins take 3.3 V only. 5 V on a pin can destroy the Pi.
- A GPIO pin cannot power a backlight LED. Check that the `BL` pin of your module only switches it. If unsure, wire it to 3.3 V and leave `backlight_pin` out.

The config refuses pins used by the DAC (18 to 21), SPI (7 to 11), the serial port (14, 15) and the ID EEPROM (0, 1). Free to use: 2 to 6, 12, 13, 16, 17 and 22 to 27.

| Key | Default | Meaning |
|---|---|---|
| `dc_pin`, `reset_pin` | required | data/command and reset pins |
| `backlight_pin` | none | leave out when the backlight is wired to power |
| `spi_port`, `spi_device` | 0, 0 | port must be 0, chip select 0 or 1 |
| `spi_mode` | 0 | use 3 for modules without a CS pin |
| `spi_speed_hz` | 40000000 | at most 62500000, lower it if the picture is broken |
| `rotation` | 0 | 0, 90, 180 or 270, clockwise |
| `player` | true | false runs the screen without `lumadeck-hifi` |
| `socket_path` | `$XDG_RUNTIME_DIR/lumadeck/player.sock` | player socket |
| `control_socket_path` | `$XDG_RUNTIME_DIR/lumadeck/screen.sock` | socket for clients of the screen |
| `state_path` | `~/.local/share/lumadeck/screen-state.json` | keeps the mode and animation over a restart |
| `animation_dir` | `~/.local/share/lumadeck/animations` | installed animations |
| `font_path` | DejaVu Sans | a built-in font is used when the file is missing |
| `music` | `~/Music` | music folder of the player, give a full path. `cover.jpg` or `cover.png` beside a FLAC file is shown, at most 2000x2000 |

Run by hand, as the same user as `lumadeckd`:

    ~/lumadeck-screen

Start at boot:

    cp ~/lumadeck-screen.service ~/.config/systemd/user/
    systemctl --user daemon-reload
    systemctl --user enable --now lumadeck-screen
    sudo loginctl enable-linger $USER

Without the last command the service starts only when you log in.

When the player goes away the screen says so, and the program keeps trying to connect, waiting up to 30 seconds between tries.

| On screen | Meaning |
|---|---|
| Connecting | just started, nothing from the player yet |
| Player offline | cannot reach the player, or it closed the connection |
| No player access | the socket belongs to another user |
| Bad player data | the player sent something this version cannot read |
| Audio player down, Playback error | the player reports why playback stopped |

A wrong config or a panel that cannot be driven cannot be shown on the screen. Read it with `journalctl --user -u lumadeck-screen`.

## Control

Clients switch the mode (`auto`, `now_playing`, `animation`, `off`) over the screen socket, see [the screen protocol](docs/screen-protocol.md). Animations are GIF files, installed over the same socket and scaled to the panel: at most 480x480 and 4 MiB each, decoded frames at most 32 MiB, 100 files and 100 MiB in all.

From the Pi, with the service running:

    ~/lumadeck-screenctl status
    ~/lumadeck-screenctl mode auto
    ~/lumadeck-screenctl picture gamma=130 saturation=120 fit=fill
    ~/lumadeck-screenctl picture reset
    ~/lumadeck-screenctl anim add rain.gif
    ~/lumadeck-screenctl anim use rain
    ~/lumadeck-screenctl anim list
    ~/lumadeck-screenctl anim rm rain

## Tests

In a new PowerShell window, without the build variables above:

    go test ./...

## Known limits

- RAM and CPU on the Pi Zero: not measured. The screen redraws about once a second while playing, only the changed box is sent.
- Long titles are cut with "...".
