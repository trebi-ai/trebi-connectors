---
description: The exit codes of vnc-cli, and the limits of the clipboard, the keyboard layout, and the protocol.
---

# Exit codes and limits

## Exit codes

| Code | Meaning |
|---|---|
| 0 | All commands completed. |
| 1 | An unexpected error, or `watch --once -d` with no stable event. |
| 2 | A bad command line. |
| 3 | The login failed, usually a wrong password. Do not try again with the same password. |
| 10 | vnc-cli cannot connect. |
| 11 | The server closed the connection. |
| 20 | A protocol error, or a TLS certificate that is not trusted. |
| 30 | A command failed, for example an area that is not on the screen, or a `resize` that the server refuses. |
| 40 | `--timeout` ended. |

## Limits

- The clipboard is UTF-8 when the server has the extended clipboard (TigerVNC 1.10 and later). On other servers it is Latin-1, and other characters do not go through.
- `type` sends keysyms. The keyboard layout of the remote computer decides the characters, so text that is not Latin can come out wrong. On QEMU, `key` also sends the scan code, so keys do not depend on the layout.
- No file transfer, no sound, and no recording.
- A capture is the current screen of the session. After an action, use `expect` or `stable` before you capture, so the screen has time to change.
- `resize WIDTH HEIGHT` asks the computer for another screen size. It gives exit code 30 when the server refuses it or cannot resize.
