---
description: Read threads, manage folders, move, archive, trash, restore, star, and mark email as read, and search email.
---

# Organize email

## Read a thread

```bash
inbox-cli thread get <thread-id>           # all messages, oldest first
inbox-cli thread get <thread-id> --text    # change the HTML to text
inbox-cli thread read <thread-id>          # mark each message as read
```

To get a thread id, use `email get <id>` (the `Thread` field) or `email list --threaded`.

## Manage folders

```bash
inbox-cli folder list
inbox-cli folder create --name "Receipts"      # the CLI makes the id from the name
inbox-cli folder rename <folder-id> --name "Bills"
inbox-cli folder delete <folder-id>            # custom folders only
```

You cannot delete the system folders (`inbox`, `sent`, `draft`, `archive`, `trash`, `spam`).

## Move, archive, trash, restore, star, and mark as read

```bash
inbox-cli email move <id> --folder receipts
inbox-cli email archive <id>      # same as --folder archive
inbox-cli email trash <id>        # same as --folder trash
inbox-cli email restore <id>      # same as --folder inbox
inbox-cli email delete <id>       # permanent, also removes the attachments

inbox-cli email star <id>            # star
inbox-cli email star <id> --unstar   # remove the star
inbox-cli email read <id>            # mark as read
inbox-cli email read <id> --unread   # mark as unread
```

## Search

`search` uses the full-text search endpoint of the Worker. Filters are optional.

```bash
# Basic
inbox-cli search --query "invoice"

# With filters
inbox-cli search \
  --query "report" \
  --folder inbox \
  --from boss@company.com \
  --has-attachment true \
  --read false \
  --date-start 2026-04-01 \
  --date-end 2026-05-01 \
  --limit 50

# JSON for scripts
inbox-cli -o json search --query "stripe receipt" \
  | jq -r '.emails[] | "\(.date)  \(.sender)  \(.subject)"'
```

These filter flags have three states: `--read`, `--starred`, `--has-attachment`. They accept `true|false|1|0|yes|no`. When you do not give one, the search does not filter on it. These filters take strings: `--folder`, `--from`, `--to`, `--subject`, `--date-start`, `--date-end`. For pages, use `--page` and `--limit`.
