---
description: Stream live Slack events as JSON lines outside Trebi, with the transport and the filters.
standalone: true
---

# Listen for events

In Trebi, the connection streams the events. Use `slack-cli listen` only when you use `slack-cli` on its own.

```bash
slack-cli listen --channel '#general' --mentions
slack-cli listen --dm --no-self --count 10 --timeout 5m
slack-cli -w T0123ABCD listen --all-workspaces --count 5
```

`slack-cli listen` prints one JSON event on each line. The token of the workspace selects the transport:

- A session token (`xoxc-`) uses the desktop client WebSocket (`wss-primary.slack.com`). It gets each event that the user sees.
- An app token (`xapp-`) uses Socket Mode (`apps.connections.open`). It gets the events that the app subscribes to, and it acks each envelope.
- An OAuth token (`xoxb-` or `xoxp-`) polls `conversations.history`. It needs `--channel`.

## Filters and limits

- `--channel`/`-c`, `--user`/`-u`, and `--type`/`-t` keep only these channels, users, and event types. You can repeat each one.
- `--thread TS` keeps one thread. `--mentions` keeps the messages that name you. `--dm` keeps the direct messages. `--no-self` drops your own events.
- `--all-workspaces`/`-A` listens on each saved workspace.
- `--count N` stops after N events. `--timeout D` stops after a time, for example `30s`.
- `--poll-interval D` sets the poll period for an OAuth token.
- `--raw` prints the raw event object.

The session socket subscribes to the channels lazily, as the Slack app does. `--eager` removes `lazy_channels`, so each channel streams at once. A stream connects again with backoff after a fault.

## The event line

Each line has `workspace`, `team_id`, `type`, `subtype`, `channel`, `user`, `ts`, `thread_ts`, `text`, `time`, and `raw`.
