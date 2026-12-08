---
description: Send text and files, the typing indicator, read receipts, and presence; WhatsApp text styles; when to reply to a mention in a group.
---

# Send on WhatsApp

**Always confirm the recipient JID and the full message text with the user before you send.**

## Text and files

```bash
whatsapp-cli send text --to 15551234567 --message "Hello from *CLI*!"
whatsapp-cli send text --to "123456789012345@g.us" --message "Team update"

whatsapp-cli send file --to 15551234567 --file ./report.pdf --caption "Q1 report"
whatsapp-cli send file --to <JID> --file /path/image.jpg --filename "photo.jpg"
whatsapp-cli send file --to <JID> --file ./clip.mp4 --mime video/mp4
```

- `--to` is a JID or a phone number (country code and number, digits only).
- `send file` sends an image, a video, an audio file, or a document. `--caption` is for images, videos, and documents. `--filename` sets the name that the recipient sees; the default is the base name of `--file`. `--mime` replaces the detected MIME type.

## Typing indicator

The chat presence shows "typing" or "recording" in a chat. WhatsApp keeps no message for it.

```bash
whatsapp-cli send chat-presence --to 15551234567
whatsapp-cli send chat-presence --to <JID> --state paused
whatsapp-cli send chat-presence --to <JID> --state composing --media audio
```

`--state` is `composing` (the default) or `paused`. `--media` is `text` (the default) or `audio` (a voice note recording).

## Read receipts

```bash
whatsapp-cli send receipt --chat 15551234567 --id <MSG_ID>
whatsapp-cli send receipt --chat <JID> --id id1 --id id2 --type read
whatsapp-cli send receipt --chat "123@g.us" --id <MSG_ID> --sender 15551234567
whatsapp-cli send receipt --chat <JID> --id <MSG_ID> --type played
```

- **Gray double checks (delivered):** WhatsApp sends them when the session is online (`send presence --state available`, or `listen --presence available` outside Trebi) and a message comes in. `send receipt` has no type for them.
- **Blue double checks (read):** `send receipt --type read` (the default). It needs one or more `--id`. `--id` is repeatable, and all ids must have the same sender.
- **Played:** `send receipt --type played`, for voice notes and view-once messages.
- In a group, `--sender` is necessary when the local store does not have the message.
- `--at` sets the read time (RFC3339 or `YYYY-MM-DD`). The default is now.
- Privacy: when the account has read receipts off, WhatsApp can sync the receipt only as `read-self` to your other devices.

## Presence

```bash
whatsapp-cli send presence --state available
whatsapp-cli send presence --state unavailable
```

`available` puts the session online. Then WhatsApp sends the delivered receipts (gray double checks) while the session is connected.

## When a process holds the connection

When `whatsapp-cli serve` (the Trebi channel) or `whatsapp-cli listen` holds the connection, each `send` command goes to that process over a Unix socket in the store folder. You do not stop it first.

## WhatsApp text styles

Use these styles in `--message` and `--caption`:

| Style | Syntax |
| --- | --- |
| Bold | `*text*` |
| Italic | `_text_` |
| Strikethrough | `~text~` |
| Monospace block | three backticks before and after |
| Inline code | `` `text` `` |
| Bulleted list | `- item` |
| Numbered list | `1. item` |
| Quote | `> text` |

## Mentions in a group

In Trebi, a `message` event can have `data.mentions`. It lists each person that the message names as `{id, name, me}`. The text shows each person as `@<name>`. `me` is true for the account of this connection. When the name is not known, the text keeps `@<number>`.

A group message that names other people and does not name you is not for you. Do not reply by default.

Reply only to add useful context that the named person possibly does not know, for example a correction or a fact from your records. Keep the reply short. Start the reply with the name of the person that it is for.

You can still record the facts of the message.

A message that names you is for you. For a message that names nobody, decide as usual.
