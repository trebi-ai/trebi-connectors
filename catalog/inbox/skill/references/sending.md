---
description: Send email, reply to and forward a message, and create, update, and send drafts.
---

# Send email

## Send a new email

```bash
# Plain text, one recipient
inbox-cli email send \
  --to alice@example.com \
  --subject "hello" \
  --body "Plain-text body."

# HTML body from a file, more than one recipient, and attachments
inbox-cli email send \
  --to "alice@example.com,bob@example.com" \
  --cc "carol@example.com" \
  --subject "Quarterly report" \
  --html --body-file /tmp/report.html \
  --attach /tmp/report.pdf \
  --attach /tmp/spreadsheet.xlsx \
  --from-name "Hello Mailbox" \
  --reply-to some@mailbox.com

# Read the body from stdin
echo "hello" | inbox-cli email send --to a@b.com --subject hi --body-file -
```

Flags:

- `--to`, `--cc`, `--bcc`: comma-separated addresses. The CLI checks each one as an RFC 5322 address.
- `--subject`: a string.
- `--body <text>` or `--body-file <path>`. Use only one of the two. `--body-file -` reads stdin.
- `--html`: send the body as HTML. Without it, the CLI sends the body as `text`.
- `--attach <path>`: you can use it more than one time. The CLI encodes the file as base64, finds the MIME type, and sets `Content-Disposition: attachment`.
- `--from-name <name>`: changes the display name of the From address. The default is the mailbox. The From email is always the active mailbox, and the API refuses all other From addresses.
- `--reply-to`: the Reply-To address.

The Worker has a rate limit for each sender. When the limit stops a call, the call gets a 429, and the CLI shows it as an error.

## Reply and forward

The Worker has an endpoint for each of these actions. The endpoint makes the RFC 5322 thread headers again (`In-Reply-To`, `References`) and adds a quoted reply block on the server. The CLI does not do this work a second time.

```bash
# Reply. The default "to" is the sender of the original, and the default subject is "Re: ..."
inbox-cli email reply <email-id> --body "Thanks, will do."

# Reply with a different subject and a cc
inbox-cli email reply <email-id> \
  --cc team@example.com \
  --subject "Re: revised plan" \
  --html --body-file /tmp/reply.html

# Forward. When the subject has no "Fwd: ...", the CLI adds it
inbox-cli email forward <email-id> \
  --to recipient@example.com \
  --body "FYI"
```

A reply does not need `--to`. A forward needs `--to`.

## Use drafts

```bash
inbox-cli draft create --to alice@b.com --subject hi --body "wip"
inbox-cli draft list
inbox-cli draft update <draft-id> --body "fresh wip"   # replaces the draft
inbox-cli draft send <draft-id>                        # sends, then deletes the draft
inbox-cli draft delete <draft-id>
```

`draft send` reads the draft, and then:

- When the draft has `in_reply_to`, it uses the `/reply` endpoint, so that the Worker makes the thread headers correctly.
- Else, it uses the usual send endpoint.

Then it deletes the original draft. Drafts keep HTML by convention, so `draft send` sends the body as HTML.
