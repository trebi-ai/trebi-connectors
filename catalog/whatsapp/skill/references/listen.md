---
description: Stream live WhatsApp events as JSON lines outside Trebi, with filters, presence, and reconnect rules.
standalone: true
---

# Listen for live events

In Trebi, the channel gives the events. Use `listen` only when you use `whatsapp-cli` on its own, for example in a long agent session. It needs a login first (`whatsapp-cli auth`).

```bash
whatsapp-cli listen
whatsapp-cli listen --presence available
whatsapp-cli listen --events messages,groups --chat <JID>
whatsapp-cli listen --events all --exclude-self
whatsapp-cli listen --raw
```

- With no `--events`, `listen` streams `messages`, `receipts`, and `connection`.
- `--presence available` puts the session online, so WhatsApp sends the delivered receipts (gray double checks) when messages come in. A read receipt still needs `send receipt`.
- `--chat` keeps one chat. `--from` keeps one sender. `--exclude-self` drops the events with `from_me=true`.
- `--raw` gives the raw whatsmeow event, not the normal shape.

## Output

Stdout is JSON lines: `{"t":"<event>","ts":"<rfc3339>","d":{...}}`. The status messages go to stderr.

Event categories for `--events` (comma-separated): `messages`, `receipts`, `connection`, `calls`, `presence`, `groups`, `appstate`, `newsletters`, `media`, `security`, `history`, and `all`. `history` is opt-in, because it gives large batches from the first sync. `all` does not include it.

## The store lock

`listen` takes the store lock, so it cannot run at the same time as `sync` on the same store. While it runs, the `send` commands and `media download` go to it over a Unix socket in the store folder. You do not stop it first. `listen` also saves each message, so the media data of a new message is in the store.

A second `listen` on the same store attaches to the first one (the anchor). It does not fail on the lock. It uses its own `--events`, `--chat`, and `--from` filter, and it streams the events that match. When the anchor stops, each attached `listen` prints a notice and exits with an error.

## Reconnect

After a disconnect, `listen` tries again with an exponential backoff: 2s, 4s, and so on, to 30s. The time limit starts at the **first** disconnect of an outage and ends at a good `connected` event. A short connection between disconnects does not reset the clock. `--max-reconnect` is the limit (default **5m**). After it, `listen` exits with an error. `0` is no limit.

`listen` exits at once, with no new try, on `logged_out`, `temporary_ban`, or `client_outdated`.
