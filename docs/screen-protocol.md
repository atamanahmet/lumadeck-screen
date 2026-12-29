# Lumadeck screen protocol, version 1

Status: draft. Everything in sections 2 to 8 is built. So is the CLI. The gateway is not. This document is the contract between the screen service and its clients (CLI, desktop, phone). "Proposed" marks a choice that is not confirmed.

## 1. Who talks to whom

The screen service owns the panel. It never needs `lumadeck-hifi` to run.

| Setup | Clients connect to | Screen reads the player |
|---|---|---|
| Screen alone | screen socket | no, `player` is off in its config |
| Screen and player | screen socket and player socket | yes |

With a player, a client opens both sockets. The player does not forward to the screen. One connection for both is the job of the gateway, see section 10.

The dependency goes one way. The screen may read the player, but each one starts and works without the other.

## 2. Transport and framing

- Unix socket, owner only (mode 0600). Path: `$XDG_RUNTIME_DIR/lumadeck/screen.sock` (proposed).
- One JSON object per line, ended by `\n`, at most 256 KiB.
- The envelope matches the player protocol, so one client library serves both.

Request, reply and event:

    {"v":1,"id":"7","cmd":"screen.set_mode","args":{"mode":"auto"}}
    {"v":1,"id":"7","ok":true,"result":{}}
    {"v":1,"id":"7","ok":false,"error":{"code":"not_found","message":"no such animation"}}
    {"v":1,"event":"screen","data":{}}

Receivers ignore unknown fields and events. A change that breaks old clients raises `v`. Clients match on `error.code`, never on `error.message`.

## 3. Modes

| Mode | Panel shows | Needs the player |
|---|---|---|
| `auto` (default) | now playing while music plays or is paused, else the selected animation | no, without it only the animation |
| `now_playing` | the now playing view | yes |
| `animation` | the selected animation | no |
| `off` | black, backlight off | no |

With no animation installed, `auto` and `animation` show a built-in idle picture. Mode and selected animation survive a restart. Player problems are shown as text in `auto` and `now_playing`.

At most 8 clients can be connected at once, a further one is closed.

## 4. Data types

Screen state, always sent whole:

    {"mode":"auto","showing":"animation","animation":"rain","player":"connected","error":null,"picture":{"brightness":100,"contrast":100,"gamma":100,"saturation":100,"fit":"fit"}}

| Field | Values |
|---|---|
| `mode` | see Modes |
| `showing` | `now_playing`, `animation`, `idle`, `message`, `off` |
| `animation` | selected name, or `null` |
| `player` | `disabled`, `connected`, `unreachable` |
| `error` | `null`, or `{code, message}` |
| `picture` | picture settings |

Picture settings, whole numbers in percent. 100 changes nothing and is the default.

| Field | Range | Effect |
|---|---|---|
| `brightness` | 10 to 150 | multiplies every channel |
| `contrast` | 50 to 200 | spreads the channels around the middle |
| `gamma` | 50 to 250 | `out = in^(gamma/100)`, above 100 darkens the middle tones |
| `saturation` | 0 to 200 | 0 is grey |

| Field | Values | Effect |
|---|---|---|
| `fit` | `fit` (default) | keeps the shape, black bars |
| | `fill` | keeps the shape, crops to the middle |
| | `stretch` | fills the panel, shape changes |

`fit` scales animations, also small ones up, with the nearest pixel. In `screen.set_picture` it may be left out, then it stays as it is.

The colour values apply to everything on the panel, not to thumbnails, in the order saturation, contrast, brightness, gamma. Mode `off` stays black. They survive a restart. This is done in software, the backlight does not dim.

Animation:

    {"name":"rain","size":183220,"frames":48,"duration_ms":3200}

## 5. Commands

| Command | Args | Result | Errors |
|---|---|---|---|
| `hello` | `{client:{name,version}}` | `{server:{name,version}, versions:[1], features:["modes","animations"]}` | |
| `subscribe` | `{topics:["screen","animations"]}` | `{}` | `invalid_args` |
| `screen.state` | | screen state | |
| `screen.set_mode` | `{mode}` | screen state | `invalid_args`, `unavailable` |
| `screen.set_picture` | `{brightness, contrast, gamma, saturation, fit?}` | screen state | `invalid_args` |
| `anim.list` | | `{animations:[...]}` | |
| `anim.select` | `{name}` | screen state | `not_found` |
| `anim.remove` | `{name}` | `{}` | `not_found` |
| `anim.thumbnail` | `{name}` | `{data}` | `not_found` |
| `anim.upload_begin` | `{name, size, sha256}` (hex) | `{upload, chunk_size}` | `invalid_args`, `already_exists`, `too_large`, `no_space`, `busy` |
| `anim.upload_chunk` | `{upload, offset, data}` | `{received}` | `invalid_args`, `not_found` |
| `anim.upload_end` | `{upload}` | animation | `not_found`, `bad_animation` |

- `subscribe` ignores topic names it does not know, so a newer client still gets the events an older screen has. Without `topics` it subscribes to all.
- `data` is base64, at most `chunk_size` bytes before encoding (128 KiB, proposed).
- One upload at a time. It is dropped when the connection closes or after 60 s without a chunk.
- `anim.select` picks the animation and does not change the mode.
- Removing the selected animation sets `animation` to `null`. Its thumbnail is deleted too.
- `anim.thumbnail` returns the thumbnail file in base64 as `data`, see section 8. `not_found` means the animation or its thumbnail is missing.
- A reply that would not fit the line limit, because of a very long `id`, is replaced by `bad_request` with a `null` id.

## 6. Events

| Event | Sent when | Data |
|---|---|---|
| `screen` | the screen state changes | screen state |
| `animations` | one is installed or removed | `{animations:[...]}` |

Both are full snapshots. A slow client gets only the newest one.

## 7. Errors

`bad_request`, `unsupported_version`, `unknown_command`, `invalid_args`, `internal` mean the same as in the player protocol. Added here: `not_found`, `already_exists`, `too_large`, `no_space`, `busy`, `bad_animation`, `unavailable` (the mode needs a player and none is configured).

## 8. Animations

An animation is one GIF file. It is data only, the service never runs anything from it.

| Limit (proposed) | Value |
|---|---|
| Size in pixels | 480x480 or smaller, scaled to the panel, see `fit` |
| File size | 4 MiB |
| Decoded frames | 32 MiB, each frame counts its width times height plus 8 KiB |
| Frame time | at least 66 ms, shorter is raised to it |
| Installed | 100 files, 100 MiB in all |

- A GIF with one frame is a still picture. Every animation repeats forever.
- `name` matches `^[a-z0-9][a-z0-9_-]{0,63}$`, so it can never be a path.
- Frames are counted before the file is decoded, so a small file cannot use up the memory.
- Allowed extensions: graphic control, comment and application. A file with a plain text extension is refused.
- Files are kept in `~/.local/share/lumadeck/animations`. A file is moved into place only after its hash and limits pass.
- An upload also saves `<name>.thumb`: the first frame as a one frame GIF, on a black canvas of the GIF's logical size, scaled down to fit 240x240 when larger. It is at most 128 KiB, so the reply fits one line. It does not count in the installed limits.
- Animations installed without a thumbnail stay without one.

## 9. CLI

`lumadeck-screenctl`, a plain client of this protocol:

    lumadeck-screenctl status
    lumadeck-screenctl mode auto
    lumadeck-screenctl picture gamma=130 saturation=120 fit=fill
    lumadeck-screenctl picture reset
    lumadeck-screenctl anim list
    lumadeck-screenctl anim add rain.gif [name]
    lumadeck-screenctl anim use rain
    lumadeck-screenctl anim rm rain

`picture` keeps the values that are not named. Without a name, `add` uses the file name in lower case with spaces as `-`. `-socket <path>` before the command picks another socket.

## 10. Desktop and phone

A Unix socket is only reachable on the Pi. A desktop can go through SSH. A phone needs a network gateway with pairing and auth, which is not built or designed. It should serve both protocols and must be designed before any network access.

## 11. Not decided

- Where the gateway lives, given that the screen must work without the player.
- How animations with their own code (not GIF) would work, if ever wanted.
- Brightness control. It needs PWM on the backlight pin.
- The frame rate the Pi Zero can hold. Not measured.
