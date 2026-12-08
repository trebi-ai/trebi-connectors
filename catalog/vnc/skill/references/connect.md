---
description: The connection inputs, the address forms, named servers, secrets, and the notes for each VNC server.
---

# Connect to a computer

## The inputs in Trebi

In Trebi, the connection has these inputs:

- "Computer address" (`VNC_SERVER`): the address of the computer. See "Addresses".
- "User name" (`VNC_USER`): the account name for a Mac with a user login (Apple Remote Desktop), or for VeNCrypt Plain. Leave it empty for a screen password only.
- "Password" (`VNC_PASSWORD`, secret): the screen sharing password, or the account password of a Mac.
- "Watch the screen for changes" (`VNC_WATCH`): `no` (default) keeps the connection for actions only. Then the connection sends no screen, clipboard, or bell events, only `state.changed` and `state.recovered`. `yes` turns on the events of [Trebi events](trebi.md).
- "Watched areas" (`VNC_AREAS`): `NAME=X,Y,W,H` in screen pixels, separated by `;`. Empty watches the whole screen as one area named `screen`.
- "Quiet time before a stable event" (`VNC_SETTLE`): default `700ms`.
- "Attach a picture to each event" (`VNC_IMAGES`): `yes` (default) adds a PNG of the area to each `screen.stable` event.

In Trebi, a command in a job uses the connection of the Trebi connection. It does not connect by itself, and it does not need the password. `--server`, `--target`, `--user`, and `--password-env` fail with "Trebi sets this value". `config set` and `config rm` fail with "Set this value in Trebi".

<!-- standalone -->

## On its own

`vnc-cli` takes `-s ADDRESS`, `--user`, and `-p ENV_NAME` (the name of an env variable that holds the password), or `VNC_SERVER`, `VNC_USER`, and `VNC_PASSWORD`. There is no `--password` flag. When the server asks for a password that is not set and stdin is a terminal, `vnc-cli` asks for it.

Named servers are in `~/.cli-tools/vnc-cli/config.toml`. Add one with `config set`, then select it with `-t NAME`:

```bash
vnc-cli config set mini --address mac-mini.local --login admin --secret-env MAC_PW --default
vnc-cli -t mini capture screen.png
vnc-cli config list
vnc-cli config rm mini
```

`--default` uses the server when no `--server` or `--target` is given. The order is the flags, then the target in the config file, then the `VNC_*` env vars.

```bash
vnc-cli -s mac-mini.local --user admin -p MAC_PW capture screen.png
vnc-cli -s 10.0.0.5:1 --timeout 60s expect login.png && vnc-cli -s 10.0.0.5:1 type --env PW --enter
vnc-cli -s 'wss://pve.example.com:8006/api2/json/nodes/pve/qemu/100/vncwebsocket?port=5900&vncticket=...' info
```

<!-- /standalone -->

## Addresses

| Form | Meaning |
|---|---|
| `HOST`, `HOST:N` | Display N (port 5900+N) when N is less than 100, else port N. |
| `HOST::PORT` | Port PORT. |
| `[v6]`, `[v6]:N`, `[v6]::PORT` | An IPv6 address. |
| `/path`, `unix:/path` | A Unix socket. |
| `ws://...`, `wss://...` | A WebSocket (noVNC, Proxmox). The path and the query stay. |

## Secrets

Type a password only with `type --env NAME` or `type --file PATH`. Never put a secret in the text of `type`, `paste`, or `run`, because other programs can see the command line and it goes into logs. In a Trebi job, give the secret to the job as an env variable and type it by name:

```bash
vnc-cli type --env DB_PASSWORD --enter
```

## Servers

| Server | Notes |
|---|---|
| macOS Screen Sharing | Uses the Apple Remote Desktop login: set the user name and the account password. A plain screen password works only when "VNC viewers may control screen with password" is on. The Mac does not send its clipboard, so `clipboard get` is empty and no `clipboard` event comes; `paste` works. The pointer is never in a capture. `key shift-a` gives "a": use `type A` for upper case. |
| TigerVNC, TurboVNC | VNC password and VeNCrypt with X509. TLSNone, TLSVnc, and TLSPlain (anonymous TLS) are not supported. Xvnc blocks an address after 5 failed logins. |
| x11vnc, LibVNCServer, wayvnc | VNC password. |
| QEMU, Proxmox | No password, VNC password, or a WebSocket address with a ticket. |
| TightVNC, UltraVNC | VNC password. |
| KasmVNC | Not supported. |

The connection flags `--encodings LIST`, `--jpeg-quality 0-9`, `--pixel-format bgrx8888|rgbx8888|rgb565`, `--tls-ca-cert FILE`, and `--tls-insecure-skip-verify` change how `vnc-cli` talks to the server.
