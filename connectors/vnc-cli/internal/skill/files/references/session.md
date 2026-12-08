---
description: The background session that keeps the connection open outside Trebi, and how to control it.
standalone: true
---

# The background session

In Trebi there is no separate session: the Trebi connection keeps the connection open. Use this topic only when you use `vnc-cli` on its own.

The first command starts a background session that keeps the connection open, and the next commands use it. A capture then takes some milliseconds.

- The session connects again when the connection drops, and a command waits for it up to `--timeout`.
- A failed login stops the session, so that a wrong password is not sent again.
- The session stops after `--idle-timeout` (default 5m, or `VNC_IDLE_TIMEOUT`) with no command.
- `--session off` connects for one command only.
- The session asks for a shared connection, so the other viewers of the computer stay connected.

```bash
vnc-cli session start
vnc-cli session status
vnc-cli session list
vnc-cli session stop
vnc-cli session stop --all
```

`session start` starts the session of the server, or shows the session that runs. `session stop --all` stops all sessions.
