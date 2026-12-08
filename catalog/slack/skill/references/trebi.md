---
description: The Slack events of a Trebi connection, their ids and data, and the search and history operations.
---

# Slack in Trebi

`slack-cli serve` connects Slack to Trebi with the trebi-connector/1 protocol. Trebi starts it. Do not run it yourself. It streams each workspace of the login. When Slack refuses one workspace, the other workspaces keep running.

## Logins

The login methods are `desktop` (the Slack app), `slk`, `token` (`xoxp-` or `xoxb-`), and `session` (`xoxc-` and the `d` cookie). Each one adds or replaces workspaces. `auth/logout` removes all of them.

- A session token streams the desktop socket, with each channel at once.
- An app token uses Socket Mode.
- An `xoxp-` or `xoxb-` token gives the operations only, with no live events.

## Events

| Type | When |
|---|---|
| `message` | A new message in a channel, a direct message, or a group |
| `mention` | A message that names you. Trebi also gets it as `message`. |
| `message.edited` | A person changed the text of a message. A change to an unfurl is not an edit. |
| `message.deleted` | A person deleted a message |
| `reaction` | A reaction on a message |
| `channel.join` | A person joined a channel |

- A message id is `<team>/<channel>/<ts>`.
- A room id is `<team>/<channel>`. The room name is `#name`, the user name (a direct message), or `a, b` (a group).
- The thread id is the thread ts. `reply_to` is the id of the root message. `sender.bot` and `sender.self` mark the bot and your own messages.
- `data` has `workspace`, `team_id`, `team_name`, `channel_id`, `ts`, and the raw Slack `event`. An edit and a delete add `previous_text`. A reaction adds `emoji`.

The connector only reads. It has no channel features (send or replay).

## Operations

Each operation reads one JSON object on stdin and writes one JSON object on stdout: `{messages, next?, total?}`. Each message has the shape of an event.

```bash
echo '{"query":"from:@ana after:2026-01-31","limit":10}' | slack-op search
echo '{"room":"T0123/C0456","thread":"1700000000.000100"}' | slack-op history
echo '{"room":"#general","before":"1700000000.000100","limit":50}' | slack-cli op history
```

- `search`: `{query, workspace?, limit?}`. The query takes the Slack search words, such as `in:#channel`, `from:@name`, and `after:2026-01-31`. The newest message comes first. The default limit is 20, and the maximum is 100.
- `history`: `{room, thread?, before?, after?, limit?, workspace?}`. `room` is a room id, a channel id, or `#name`. `thread` reads the replies of a thread. The oldest message comes first. The default limit is 50, and the maximum is 200. To read older messages, give the `next` value of the last result to `before`.

`slack-op` is a copy of `slack-cli` that `scripts/build.sh` writes: `slack-op search` is `slack-cli op search`. Trebi does not let an operation program also be a run command.

## Check the entry

`serve --sandbox` runs against a fake Slack in the process (`internal/fakeslack`) for `trebi connector conformance`. Check the catalog entry `catalog/slack` from the repository root with `scripts/validate.sh --conformance slack`.
