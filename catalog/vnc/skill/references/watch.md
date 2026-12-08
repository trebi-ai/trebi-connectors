---
description: Watch areas of the screen with vnc-cli watch, the JSON events, the flags, and how to pick the areas.
---

# Watch the screen

`vnc-cli watch` writes one JSON object on each line. The events and the fields are those of `glkvm-cli watch`.

```bash
vnc-cli watch -a clock=1700,0,220,40 -a dialog=600,300,700,400 --settle 1s
vnc-cli watch --once -d 2m
vnc-cli watch -a dialog=600,300,700,400 --events change,stable --save ./frames
```

`watch --once -d 2m` exits with 0 at the first stable event, and with 1 after 2 minutes with none.

## Events

| Event | When |
|---|---|
| `ready` | The start. It gives the areas, the reference size `ref`, and the screen `picture`. |
| `change` | An area starts to change: `changed_pct`, `changed_px`, `bbox`. |
| `stable` | The area has not changed for `--settle`: `changing_ms`, `bbox`. This state is the new base. |
| `clipboard` | The clipboard changed: `text`. |
| `bell` | The computer rang the bell. |
| `resize` | The screen size changed: `size`. A new `ready` follows. The areas scale with the screen. |
| `cursor` | The pointer shape changed. Only with `--events ...,cursor`. |
| `disconnected`, `connected` | The connection dropped, and came back. A new `ready` follows. |

## Flags

- `-a [NAME=]X,Y,W,H`: an area. Repeat it for more areas.
- `--ref W[xH]`: the size that the area coordinates refer to.
- `--threshold 0.5`: the percent of the area pixels that must change.
- `--min-pixels 16`: the fewest changed pixels for a change.
- `--pixel-delta 24`: the brightness difference (0-255) that counts as a changed pixel.
- `--settle 700ms`: no change for this long ends a change.
- `--max-fps 10`: the most checks each second.
- `--events LIST`: the events to write.
- `--save DIR`: a PNG of the area with each change and stable event.
- `--once`: exit after the first stable event. `-d D`: exit after this time.

## Pick the areas

A clock, a blinking text cursor, or an animation in an area gives events each time it changes. Make the areas small and keep them away from these parts. To find the coordinates, take a capture first and read the pixel positions from it.
