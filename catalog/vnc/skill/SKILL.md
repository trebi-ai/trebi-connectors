---
name: vnc-cli
description: >
  See and control the screen of another computer over VNC (macOS Screen Sharing, Linux, Windows, QEMU and Proxmox consoles). Use when the user wants a picture of a remote screen, wants to type or click on it, wants to wait until something shows on it, or wants to start work when an area of the screen changes, a dialog shows, or the clipboard changes.
  Triggers: "remote screen", "screen sharing", "vnc", "take a screenshot of the remote computer", "type on the other computer", "click on the remote screen", "wait for the login screen", "watch the screen", "screen changed", "remote clipboard", "proxmox console", "qemu console".
---

# vnc-cli: the screen of another computer

`vnc-cli` connects to a VNC server. It takes pictures of the screen, types, moves and clicks the pointer, waits for a picture or for a quiet screen, sets and reads the clipboard, and watches areas of the screen for changes. It is a Go port of vncdotool, and it plays vncdotool `.vdo` scripts.

Run `vnc-cli skills commands` to see all commands. Add a command path to see its flags, for example `vnc-cli skills commands type`.

## Connect

In Trebi, a command in a job uses the connection of the Trebi connection. It does not connect by itself, and it does not need the password. When the connection does not run in Trebi, a command fails with exit 10.

<!-- standalone -->

On its own, `vnc-cli` takes `-s ADDRESS`, `--user`, and `-p ENV_NAME` (the name of an env variable that holds the password), or the env vars `VNC_SERVER`, `VNC_USER`, and `VNC_PASSWORD`. The first command starts a background session, so each command after it takes milliseconds. Read [the background session](references/session.md).

<!-- /standalone -->

For the inputs, the address forms, named servers, secrets, and the notes for each VNC server, read [connect](references/connect.md).

## See the screen

```bash
vnc-cli capture screen.png
vnc-cli capture -r 0,0,800,600 area.png
vnc-cli info
```

- `capture` saves the screen, or an area of it, as png, jpg, gif, or bmp. `-` writes PNG to stdout.
- The pointer is not in the picture by default. `--cursor local` draws it. `--cursor server` lets the server draw it on a second connection, so it does not work in Trebi.
- `info` shows the desktop name, the size, the pixel format, and the protocol.
- A capture is the current screen. After an action, use `expect` or `stable` before you capture, so that the screen has time to change.

## Type and press keys

```bash
vnc-cli type "hello" --enter
vnc-cli type --env DB_PASSWORD --enter
vnc-cli key ctrl-alt-del
vnc-cli key cmd-space
```

- `type` types text. `-` reads it from stdin. `--enter` presses enter after it. `--human` types with random pauses. `--force-caps` holds shift for upper case letters.
- `key` presses keys or combos: `enter`, `esc`, `tab`, `ctrl-c`, `ctrl-alt-del`, `cmd-space`, `f5`, `Down`, or a keysym such as `0xff0d`. `key down KEY` and `key up KEY` hold and release one key.
- Type a password only with `type --env NAME` or `type --file PATH`. Never put a secret in the text of `type`, `paste`, or `run`, because other programs can see the command line and it goes into logs. In a Trebi job, give the secret to the job as an env variable and type it by name.

## Move the pointer and click

```bash
vnc-cli move 400 300
vnc-cli click 1
vnc-cli drag 600 300 --step 10
vnc-cli scroll 0 3
```

- `click [BUTTON]` clicks at the pointer: 1 left (default), 2 middle, 3 right.
- `mouse down BUTTON` and `mouse up BUTTON` hold and release a button.
- `scroll DX DY` turns the wheel. DY > 0 scrolls down.

## Wait for the screen

```bash
vnc-cli --timeout 60s expect login.png
vnc-cli --timeout 30s stable 2 -r 0,0,800,600
```

- `expect FILE [-r X,Y]` waits until the screen, or the area at X,Y, matches a picture.
- `stable SECONDS [-r X,Y,W,H]` waits until the screen, or the area, shows no change for SECONDS.
- Always set `--timeout` on `expect` and `stable`. Without it they wait for ever. When the time ends, the exit code is 40.
- `--fuzz N` and `--blur N` set how close a match must be.

## Chain commands on one connection

```bash
vnc-cli run -- move 400 300 click 1 type "hello" key enter
vnc-cli run script.vdo
```

`run` plays a vncdotool `.vdo` script, or a chain of commands after `--`. `--delay N|MIN-MAX` sets the milliseconds between actions and typed keys.

## Clipboard

`vnc-cli paste TEXT` (or `-`, or `--file PATH`) sets the clipboard of the computer. `vnc-cli clipboard get` reads it. A Mac does not send its clipboard.

## Watch the screen

```bash
vnc-cli watch -a dialog=600,300,700,400 --settle 1s
vnc-cli watch --once -d 2m
```

`watch` writes one JSON object on each line for each change of the watched areas. For the events, the flags, and how to pick the areas, read [watch](references/watch.md).

## In a Trebi run

The connection sends events when an area of the screen changes, when the clipboard changes, and when Trebi cannot reach the computer. Read [Trebi events](references/trebi.md).

## Notes for agents

- Use `-j` when you parse the output.
- Exit code 3 is a failed login. Do not try again with the same password.
- For all exit codes and the limits of the clipboard, the keyboard layout, and the servers, read [limits](references/limits.md).
