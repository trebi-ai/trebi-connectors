---
name: discord-cli
description: >
  Discord CLI tool for bots. Use when the user wants to send/read/search Discord messages,
  manage channels/threads/reactions, show a typing indicator, listen to real-time gateway
  events, or automate Discord bot actions.
  Triggers: "send discord message", "list discord channels", "search discord", "listen to discord",
  "discord bot", "react on discord", "create discord thread", "discord typing", "bot is typing",
  "channel typing".
---

# discord-cli — Discord CLI

Go CLI for Discord bot work: messages, channels, threads, reactions, and typing indicators. Binary: `discord-cli`.

Put each flag before the positional arguments, for example `discord-cli message list --limit 50 <channel_id>`. The CLI ignores a flag after a positional argument. Put a global flag (`--json`, `-j`) before the command. Run `discord-cli skills commands` to see all commands, and add a command path to see its flags, for example `discord-cli skills commands message send`.

## Auth

In Trebi, the token comes only from the `DISCORD_TOKEN` input of the connection. Change the token in the Trebi connection settings.

```bash
discord-cli auth show              # show the masked token and its source
discord-cli auth test              # GET /users/@me
```

<!-- standalone -->

Outside Trebi, the token comes from the `--token` flag, then the `DISCORD_TOKEN` env, then the `DISCORD_BOT_TOKEN` env, then the nearest `.env` from the current folder up, then `~/.cli-tools/discord-cli/config.json`. In Trebi mode, `--token` and `auth set` fail.

```bash
discord-cli auth set <token>       # save the token to ~/.cli-tools/discord-cli/config.json
discord-cli --token <token> ...    # use this token for one command
```

<!-- /standalone -->

## Messages

```bash
discord-cli message send <channel_id> "text"
discord-cli message send --embed-title "T" --embed-desc "D" --embed-color 0xff0000 <channel_id> "text"
discord-cli message send --file ./a.png --file ./b.pdf <channel_id> "text"
discord-cli message list --limit 50 --before 2025-06-01 <channel_id>
discord-cli message get <channel_id> <msg_id>
discord-cli message edit <channel_id> <msg_id> "new text"
discord-cli message delete <channel_id> <msg_id>
discord-cli message reply --file ./img.png <channel_id> <msg_id> "text"
discord-cli message search -c <channel> -q "query" --limit 1 --scan 200 --author "user" --before 2025-06-01
discord-cli message bulk-delete <channel_id> <id1> <id2> ...
```

- `--before` and `--after` take a message id (digits), a date (`2025-01-15`), or an RFC 3339 time (`2025-01-15T00:00:00Z`).
- `search` takes flags only: `-c`/`--channel` (an id or `#name`), `-q`/`--query`, `--scan` (the messages to read, default 100, with pages), and `-n`/`--limit` (the most results, 0 is all).
- `search` finds the text in the content and in the embed text (title, description, footer, author, and fields).

## Read a conversation

Read the earlier messages of a channel or a thread with `message list`. A thread id is a channel id, so give the thread id as the channel.

```bash
discord-cli message list --limit 50 <thread_id>
discord-cli message list --limit 50 --before <message_id> <thread_id>
```

Use `--before` with the oldest message id that you have to read older messages. Use `--after` to read newer messages.

## Reactions

```bash
discord-cli reaction add <channel_id> <msg_id> 👍
discord-cli reaction add <channel_id> <msg_id> fire:123456   # custom emoji
discord-cli reaction remove <channel_id> <msg_id> 👍
discord-cli reaction list <channel_id> <msg_id>
discord-cli reaction users --limit 50 <channel_id> <msg_id> 👍
```

## Threads

```bash
discord-cli thread create --auto-archive 60 <channel_id> <msg_id> "thread name"
discord-cli thread list <guild_id>                    # active threads
discord-cli thread list --archived <channel_id>       # archived threads
discord-cli thread send --file ./f.txt <thread_id> "text"
discord-cli thread archive <thread_id>
discord-cli thread unarchive <thread_id>
discord-cli thread rename <thread_id> "new name"
discord-cli thread add-member <thread_id> <user_id>
discord-cli thread remove-member <thread_id> <user_id>
```

## Channels and servers

```bash
discord-cli channel list                              # all servers
discord-cli channel list --server <guild_id>          # one server
discord-cli channel info <channel_id>
discord-cli channel create --type text --topic "desc" <guild_id> "name"   # text|voice|category|forum
discord-cli channel edit --name "new" --topic "t" --slowmode 5 --nsfw <channel_id>
discord-cli channel delete <channel_id>
discord-cli server list --counts                      # the servers of the bot, with member counts
discord-cli server info <server_id>
```

## Typing

`channel typing` shows "bot is typing…" for about 10 seconds. It calls `POST /channels/{id}/typing` (no body). Discord has no stop call. A thread id and a DM channel id also work. Call it before a slow reply, and call it again each 8 to 10 seconds during long work:

```bash
discord-cli channel typing "$CHANNEL"
# ... make the answer ...
discord-cli message send "$CHANNEL" "here's the answer"
```

`discord-cli --json channel typing <channel_id>` prints `{"channel_id":"...","ok":true}`.

<!-- standalone -->

To read live gateway events outside Trebi, read [listen](references/listen.md).

<!-- /standalone -->

## As a Trebi channel

Trebi starts `discord-cli serve`, which speaks the `trebi-connector/1` protocol on stdin and stdout, and gives the token in `DISCORD_TOKEN`. Do not run it yourself. `discord-cli serve --sandbox` runs the same adapter over a fake Discord, for tests. The bot needs the Message Content intent.

- Events: `message` (a new message), `reaction` (a reaction on a message), and `reaction.removed` (a removed reaction). The room of a message in a thread is the parent channel, and the thread is the thread id.
- Rooms: `rooms.list` lists the text channels of each server and the known DMs. `rooms.open` opens the DM with a user id.
- Threads: `threads` lists the active threads of a channel, then its archived public threads. `threads.create` and `threads.archive` make and close a thread.
- Messages: `history` reads earlier messages, and `replay` sends the messages that came during a stop (not the reactions). `edit` changes a sent message. With `replies`, an event of a reply has the id of the quoted message, and a send can reply to a message.
- `typing` shows the typing indicator. `seen` adds the 👀 reaction, because a bot has no read receipts. `reactions` adds a reaction, and `reactions.remove` removes the reaction of the bot.
- Files: `attachments.in` (files on received messages), `attachments.out` (files on sent messages), and `attachments.get` (download a file of a message).
