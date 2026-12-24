---
description: Listen to Discord gateway events as JSON lines outside Trebi, with the event groups, the filters, and the thread fields.
standalone: true
---

# Listen to gateway events

In Trebi, do not use `listen`. The connection sends the `message`, `reaction`, and `reaction.removed` events.

`listen` opens a WebSocket to the Discord gateway. It writes one JSON line on stdout for each event, until you stop it.

```bash
discord-cli listen                                                          # all events
discord-cli listen --events messages,reactions --server <guild_id> --channel <channel_id>
discord-cli listen --events messages,threads --server <guild_id> --channel <parent_channel_id>
discord-cli listen --include-bots
```

## Event groups

`--events` takes a comma list of groups: `messages`, `reactions`, `members`, `voice`, and `threads`. The default is all groups.

| Group | Discord `t` values |
|------------|--------------------|
| `messages` | `MESSAGE_CREATE`, `MESSAGE_UPDATE`, `MESSAGE_DELETE` |
| `reactions`| `MESSAGE_REACTION_ADD`, `MESSAGE_REACTION_REMOVE` |
| `members`  | `GUILD_MEMBER_ADD`, `GUILD_MEMBER_REMOVE` |
| `voice`    | `VOICE_STATE_UPDATE` |
| `threads`  | `THREAD_CREATE`, `THREAD_UPDATE`, `THREAD_DELETE`, `THREAD_LIST_SYNC`, `THREAD_MEMBER_UPDATE` |

- `messages` asks for the server and the DM intents (`GUILD_MESSAGES | DIRECT_MESSAGES | MESSAGE_CONTENT`). A DM to the bot is a `MESSAGE_CREATE` with an empty or `null` `guild_id`.
- `threads` needs only the `GUILDS` intent, which is always on. Use it for the start, the change, and the end of a thread. A message in a thread is in `messages`, with `channel_id` set to the thread id.

## The event line

Each line has the Discord dispatch shape: `{"t":"<EVENT_TYPE>","d":{...}}`. The CLI drops the messages of bots. Add `--include-bots` to keep them. A thread event has no author, so the CLI never drops it.

For a message in a thread, Discord sets `d.channel_id` to the thread id, not to the parent channel. The CLI adds `d.parent_id` to `MESSAGE_*` and `MESSAGE_REACTION_*` events when it knows that the channel is a thread. It knows this from the `THREAD_*` events, from the `CHANNEL_*` events of threads, or from one `GET /channels/{id}` call. A message in the parent channel has no `parent_id`.

```json
// a message in a thread under #marketing-sling
{"t":"MESSAGE_CREATE","d":{"id":"...","channel_id":"<thread_id>","parent_id":"1502847711018356766","guild_id":"...","content":"...","author":{...}}}

// a message in the parent text channel (no parent_id)
{"t":"MESSAGE_CREATE","d":{"id":"...","channel_id":"1502847711018356766","guild_id":"...","content":"...","author":{...}}}
```

A jobi check: when `!!event.d.parent_id` is true, the message or the reaction is in a thread. Reply to `event.d.channel_id` (the thread id). The parent text channel is `event.d.parent_id`.

## Filters

The CLI applies the filters after it receives each event.

- `--server`: the `guild_id` must be the same. This drops the DMs.
- `--channel`: that channel **and its threads**. A message or a reaction event passes when its `channel_id` is a thread of the channel. A `THREAD_*` event passes on the thread `id` or on its `parent_id`. The CLI learns the parent of each thread from the `THREAD_*` events and the `CHANNEL_*` events of threads. It can find an unknown thread id one time with `GET /channels/{id}`.

Example: a channel and its threads (`#marketing-sling`):

```bash
discord-cli listen --events messages,threads \
  --server 1053623890653499413 \
  --channel 1502847711018356766
```
