---
description: Get older messages of a chat from the phone (history backfill), and download the media of a message.
---

# Older messages and media

## Get older messages

`history backfill` asks your primary phone for the messages before the oldest message of the chat in the local store. The phone must be online. It is best-effort: WhatsApp possibly does not give the full history.

```bash
whatsapp-cli history backfill --chat <JID> --requests 5 --count 50
whatsapp-cli history backfill --chat <JID> --requests 3 --count 50 --idle-exit 5s
```

- `--chat` is necessary.
- `--count` is the number of messages for each request. Use `50`, the default and the recommended value.
- `--requests` is the number of requests (default 1). `--wait` is the time to wait for each answer (default 60s). `--idle-exit` stops when no data comes for this time (default 5s).

Then read the chat again with `messages list`.

`history backfill` needs the WhatsApp connection of the store for itself. It does not go through `serve` or `listen`. While one of these runs, it fails with "store is locked". In Trebi, this is the case while the channel runs. There, the `history` channel feature gives Trebi the earlier messages.

### Backfill all known chats

This is slow.

```bash
whatsapp-cli --json chats list --limit 100000 \
  | jq -r '.data[].JID' \
  | while read -r jid; do
      whatsapp-cli history backfill --chat "$jid" --requests 3 --count 50
    done
```

## Download media

`media download` downloads the image, video, audio, or document of a message in the local store. `--chat` and `--id` are necessary.

```bash
whatsapp-cli media download --chat <JID> --id <MSG_ID>
whatsapp-cli media download --chat <JID> --id <MSG_ID> --output /tmp/out.jpg
```

- `--output` is a file or a folder. The default is `media/<chat>/<message id>/` in the store.
- When `serve` (the Trebi channel) or `listen` holds the connection, the download goes to that process over a Unix socket in the store folder, as `send` does. You do not stop it first.
- A live `listen` or `serve` also saves each message, so the media data of a new message is in the store.
