---
name: inbox-cli
description: >
  Go CLI for Agentic Inbox, a self-hosted email client on Cloudflare Workers behind Cloudflare Access. Use when the user asks to list, read, send, reply to, forward, search, move, flag, or draft email, or to manage the mailboxes of an Agentic Inbox Worker. It supports attachments, threads, folders, and full-text search. It authenticates with a Cloudflare Access service token or `cloudflared`. Triggers: "send an email from inbox-cli", "check my inbox", "list emails in X mailbox", "search emails for Y", "reply to email <id>", "download attachment".
---

# inbox-cli

`inbox-cli` is a Go CLI for the REST API of an [Agentic Inbox](https://github.com/cloudflare/agentic-inbox) Worker. Agentic Inbox is a self-hosted email client on Cloudflare Workers, Durable Objects, and R2. The Worker serves `/api/v1/*`, and the CLI covers all of that API for people and for shell scripts.

To check the connection, run `inbox-cli auth status`. The output must be `OK — base URL <url> reachable, auth=service_token`.

## Topics

Read a topic only when the task needs it.

- [Sending](references/sending.md): send email, reply, forward, and use drafts.
- [Organize](references/organize.md): read threads, manage folders, move, archive, trash, restore, star, mark as read, and search.
- [Attachments](references/attachments.md): list and download the attachments of an email.
- [Setup](references/setup.md): log in, find the cause of an auth fault, and find the files of the CLI.

## Global flags

Put a global flag before the subcommand.

| Flag | Meaning |
| --- | --- |
| `--mailbox <id>` | The mailbox for the command. When you do not give it, the CLI uses `default_mailbox` from the config, and then the only mailbox if exactly one exists. |
| `--base-url <url>` | Overrides the saved base URL for one command. |
| `-o, --output table\|json` | `table` (default) is for people. `json` is for scripts. **Always use `-o json` when you send the output to `jq` or keep structured output.** |
| `--verbose` | Writes the HTTP request and response details to stderr. `-v` is `--version`: do not use it for `--verbose`. |
| `--no-color` | Turns off color. |

`INBOX_CLI_DEBUG=1` does the same as `--verbose`.

These env vars override the config: `INBOX_CLI_BASE_URL`, `INBOX_CLI_MAILBOX`, `INBOX_CLI_AUTH`, `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET`, `INBOX_CLI_CONFIG`.

## Command tree

```
inbox-cli auth        login | status | logout | show
inbox-cli config      show | path
inbox-cli mailbox     list | get <id> | create | update <id> | delete <id> | use <id>
inbox-cli email       list | get <id> | send | reply <id> | forward <id> |
                      delete <id> | move <id> | archive <id> | trash <id> |
                      restore <id> | star <id> | read <id> | headers <id>
inbox-cli draft       create | update <id> | list | send <id> | delete <id>
inbox-cli thread      get <id> | read <id>
inbox-cli folder      list | create | rename <id> | delete <id>
inbox-cli search      --query <q> [filters]
inbox-cli attachment  list <email-id> | download <email-id> <attachment-id>
```

## Manage mailboxes

```bash
inbox-cli mailbox list                          # table for people
inbox-cli -o json mailbox list                  # for scripts
inbox-cli mailbox get hello@example.com         # one mailbox and its settings
inbox-cli mailbox create --email new@example.com --name "New Mailbox"
inbox-cli mailbox use me@example.com            # set the default in the config
inbox-cli mailbox delete old@example.com
```

Most commands accept `--mailbox <id>`. Set a default with `mailbox use`, so that you do not give it each time.

## List and read email

```bash
# The default folder is "inbox"
inbox-cli email list                                    # first page, default sort=date desc
inbox-cli email list --folder sent --limit 50
inbox-cli email list --folder draft
inbox-cli email list --folder archive --threaded        # one row for each thread
inbox-cli email list --folder inbox --sort subject --desc=false

# JSON for more processing
inbox-cli -o json email list --folder inbox --limit 20 \
  | jq '.emails[] | {id, sender, subject}'

# One message (the default changes the HTML to plain text)
inbox-cli email get <email-id>
inbox-cli email get <email-id> --raw                    # raw HTML body
inbox-cli email headers <email-id>                      # raw_headers JSON
```

Folder ids: `inbox`, `sent`, `draft`, `archive`, `trash`, `spam`, and each custom folder that `folder create` makes.

## Output

- **`table` (default)**: aligned columns for a list, and labeled key and value lines for one record. The CLI cuts long fields and adds `…`.
- **`-o json`**: the raw API JSON, with indents. **Use it each time another tool parses the output.** A list is usually `{ "emails": [...], "totalCount": N }`.

## Common tasks

**Find the unread email in the inbox.**
```bash
inbox-cli -o json search --query "" --folder inbox --read false --limit 50 \
  | jq -r '.emails[] | "\(.id)\t\(.sender)\t\(.subject)"'
```

**Read the latest message and reply.**
```bash
ID=$(inbox-cli -o json email list --folder inbox --limit 1 | jq -r '.emails[0].id')
inbox-cli email get "$ID" --raw
inbox-cli email reply "$ID" --body "Got it, thanks."
```

**Save all attachments of a thread.**
```bash
THREAD=<thread-id>
mkdir -p ./out
for eid in $(inbox-cli -o json thread get "$THREAD" | jq -r '.[].id'); do
  for aid in $(inbox-cli -o json attachment list "$eid" | jq -r '.[].id'); do
    inbox-cli attachment download "$eid" "$aid" --out "./out/${eid}_${aid}"
  done
done
```

**Send an HTML notification from a template.**
```bash
cat > /tmp/notify.html <<'HTML'
<p>Build <strong>$BUILD_ID</strong> finished: <code>$STATUS</code></p>
HTML
inbox-cli email send \
  --to ops@example.com \
  --subject "Build $STATUS" \
  --html --body-file /tmp/notify.html
```

## Important behaviors

- **`-v` is `--version`, not verbose.** For HTTP traces, use `--verbose` or `INBOX_CLI_DEBUG=1`.
- **Mailbox order**: the `--mailbox` flag, then `default_mailbox` from the config, then the only mailbox (if exactly one exists). Else the command fails.
- **The CLI checks the recipients** (RFC 5322) before the call.
- **The Worker sets the From address to the mailbox.** You can only change `--from-name`. The CLI never asks for a From email.
- **A reply does not need `--to`.** When you do not give it, the CLI gets the original message and uses its sender. A forward needs `--to`.
- **Attachments**: use `--attach <path>`. The CLI also accepts the `@` prefix, for example `--attach @/tmp/file.pdf`. It finds the MIME type from the file extension.
- **Drafts keep HTML** by convention. `draft send` sends the body as HTML.
- **The CLI makes a custom folder id from the name**: a space becomes a dash, and it removes punctuation. Use `folder list` to find the id.
- **`email delete` also removes the attachments from R2.** You cannot get them back.
- **No separate command lists the spam folder.** Use `email list --folder spam`.

These commands change or send data: `send`, `reply`, `forward`, `draft send`, `delete`, `move`, `archive`, `trash`, `restore`, `star`, `read`, `create`, `update`, `rename`, and `mailbox use`.

For the exact flags of a command, run `inbox-cli <command> --help`.
