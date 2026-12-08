---
description: The events of a VNC connection in Trebi, and how a job waits for the screen.
---

# VNC in Trebi

`vnc-cli serve` keeps the connection, sends the events, and runs the commands of jobs. Trebi starts it. A command in a job goes through it. When the connection does not run in Trebi, a command fails with exit 10 and "the connection to this computer does not run in Trebi".

The room is the computer: its address, with the desktop name as the room name.

## Events

The screen, clipboard, and bell events come only when "Watch the screen for changes" is `yes`. With `no`, a job that runs on `screen.stable` never starts. Then use `vnc-cli stable` or `vnc-cli expect` in the job to wait for the screen.

- `screen.changed`: a watched area starts to change. `data` has the watch fields (`area`, `rect`, `changed_pct`, `changed_px`, `bbox`).
- `screen.stable`: the area stopped changing. `data` adds `changing_ms`. With "Attach a picture to each event" set to yes, the attachment is a PNG of the area. Trebi keeps the newest 200 pictures.
- `clipboard.changed`: `data.text` is the new clipboard text.
- `bell`: the computer rang the bell.
- `screen.resized`: `data.size` has `width` and `height`.
- `state.changed` with key `reachable`: Trebi cannot reach the computer. `state.recovered`: Trebi can reach it again.

A wrong password stops the connection and asks for new inputs, so that the computer does not block Trebi. When Trebi cannot reach the computer, it gives an error, and Trebi tries again with a longer wait each time, up to 30s.

## Wait in a job

```bash
vnc-cli --timeout 30s stable 2 -r 0,0,800,600 && vnc-cli capture -r 0,0,800,600 area.png
```

`serve --sandbox` watches a fake screen in the same process, for the conformance check.
