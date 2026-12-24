---
name: whatsapp-cli
description: >
  Interact with WhatsApp via whatsapp-cli (WhatsApp Web protocol / whatsmeow).
  Use when the user wants to send WhatsApp messages (text or files), sync/fetch
  latest messages, search message history, manage groups/chats/contacts, download
  media, backfill older history, or stream live events. Authenticates once via QR;
  session + local SQLite store under ~/.whatsapp-cli, or in the connection folder in Trebi.
  Triggers: "send WhatsApp", "check my WhatsApp", "sync WhatsApp", "latest messages",
  "WhatsApp group", "message someone on WhatsApp", "pull WhatsApp history", "whatsapp-cli".
---

# whatsapp-cli: send and read WhatsApp messages

`whatsapp-cli` uses your own WhatsApp account through the WhatsApp Web protocol (whatsmeow). It keeps the messages in a local SQLite store with full-text search, so the read commands work offline. It is not affiliated with WhatsApp.

Add `--json` to get JSON: `{"success": true, "data": ..., "error": null}`. Put a global flag (`--json`, `--timeout`) before or after the command. `--timeout` is 5m by default. Run `whatsapp-cli skills commands` to see all commands. Add a command path to see its flags, for example `whatsapp-cli skills commands send file`.

## When to use

- Send a message or a file on WhatsApp.
- Read the latest messages of a chat, or search the message history.
- Find a chat, a contact, or a group, and its JID.
- Download the media of a message.
- Get older messages of a chat, or manage a group.

## In a Trebi run

The WhatsApp connection is a Trebi channel. Trebi starts `whatsapp-cli serve`, which holds the WhatsApp connection. Trebi gives two event types:

- `message`: a new message in a chat. `data.push_name` is the name of the sender. `data.mentions` lists the people that the message names (read [send](references/send.md) for the reply rules).
- `reaction`: a reaction on a message, with `data.emoji`, `data.message_id`, and `data.message_text` (when the store has that message).
- `reaction.removed`: a person removed a reaction. It has the same data. `data.emoji` is empty, because WhatsApp does not name the removed emoji.

The channel features are `rooms.list`, `rooms.open`, `history`, `replay`, `typing`, `seen`, `reactions`, `reactions.remove`, `attachments.in`, `attachments.out`, `attachments.get`, and `replies`. Trebi uses them for the conversation of the run: chats, earlier messages, missed events, the typing indicator, read receipts, reactions, files in and out, and quoted replies.

- Trebi sets the store. Do not use `--store`: it fails with "--store: Trebi sets this value".
- The phone shows this linked device with the name of the `WA_DEVICE_NAME` input.
- The read commands read the store of the connection. They work while the channel runs.
- The `send` commands and `media download` go through the channel.
- `history backfill`, `contacts refresh`, and each `groups` command other than `groups list` need the WhatsApp connection for themselves. While the channel runs, they fail with "store is locked".

## JID format

- A person: `15551234567@s.whatsapp.net`. `--to` also accepts the phone number alone: the country code and the number, digits only (`15551234567`). The CLI does not remove a `+`.
- A group: `123456789012345@g.us`. Older clients can use a form with a hyphen.

Find a JID first:

```bash
whatsapp-cli --json chats list --query "Alice" | jq -r '.data[0].JID'
```

## Find chats, contacts, and groups

```bash
whatsapp-cli chats list --limit 50 --query "John"
whatsapp-cli chats show --jid <JID>
whatsapp-cli contacts search "Alice"
whatsapp-cli contacts show --jid <JID>
whatsapp-cli groups list --query "Project"
```

`contacts refresh` copies the contacts of the WhatsApp session into the local store. Aliases and tags are local notes on a contact. WhatsApp does not get them.

```bash
whatsapp-cli contacts alias set --jid <JID> --alias "Boss"
whatsapp-cli contacts alias rm --jid <JID>
whatsapp-cli contacts tags add --jid <JID> --tag work
whatsapp-cli contacts tags rm --jid <JID> --tag work
```

To change a group, read [groups](references/groups.md).

## Read and search messages

The `messages` commands read the local store. `--after` and `--before` take RFC3339 or `YYYY-MM-DD`. `messages search` uses FTS5 when the store has it, and LIKE when not. `--type` is `image`, `video`, `audio`, or `document`.

```bash
whatsapp-cli messages list --chat <JID> --limit 50
whatsapp-cli messages list --after 2026-03-01 --before 2026-04-01
whatsapp-cli messages search "invoice" --limit 20
whatsapp-cli messages search "meeting" --chat <JID> --after 2026-03-01
whatsapp-cli messages search "photo" --type image
whatsapp-cli messages show --chat <JID> --id <MSG_ID>
whatsapp-cli messages context --chat <JID> --id <MSG_ID> --before 5 --after 5
```

## Read a conversation

Read the earlier messages of a chat with `messages list`. WhatsApp has no threads. A conversation is a DM or a group. A reply quotes an earlier message of the same chat. In Trebi, the messages of one group go to the same run while that run is live.

```bash
whatsapp-cli --json messages list --chat <JID> --limit 50
whatsapp-cli --json messages list --chat <JID> --before <time> --limit 50
whatsapp-cli messages show --chat <JID> --id <MSG_ID>
```

The JSON of `messages list` is `data.messages`. In each message, `MsgID` is its id and `ReplyToID` is the id of the quoted message. Use `messages show` with that id to read the quoted message. When the local store has no older messages, read [history](references/history.md).

## Send a message

**Always confirm the recipient JID and the full message text with the user before you send.**

```bash
whatsapp-cli send text --to 15551234567 --message "Hello from *CLI*!"
whatsapp-cli send text --to "123456789012345@g.us" --message "Team update"
whatsapp-cli send file --to <JID> --file ./report.pdf --caption "Q1 report"
```

For files, the typing indicator, read receipts, presence, the WhatsApp text styles, and the mentions in a group, read [send](references/send.md).

## Download media

```bash
whatsapp-cli media download --chat <JID> --id <MSG_ID>
whatsapp-cli media download --chat <JID> --id <MSG_ID> --output /tmp/out.jpg
```

With no `--output`, the file goes to `media/<chat>/<message id>/` in the store.

## Agent workflows

**Search, then reply (after the user confirms the send)**

```bash
whatsapp-cli messages search "proposal" --chat <JID>
whatsapp-cli send text --to <JID> --message "Updated proposal attached"
```

<!-- standalone -->

Outside Trebi, the store gets new messages only while `sync` or `listen` runs. Before you read or send, run a one-time sync when you need fresh data:

```bash
whatsapp-cli sync --once --json --idle-exit 5s && whatsapp-cli messages list --limit 15
```

To log in, to sync, and to find the store, read [setup](references/setup.md). To stream live events as JSON lines, read [listen](references/listen.md).

<!-- /standalone -->

## Best practices

1. **Never send without explicit user confirmation** of the recipient and the message text.
2. Use `--json` and `jq` to parse the output.
3. Run `whatsapp-cli skills commands <path>` or `<command> --help` before you use a command.
4. One process at a time holds the WhatsApp connection of a store. The `send` commands and `media download` go through that process. The other commands that go online fail with "store is locked" while it runs.
