---
description: Read, compose, reply to, forward, draft, mark as read, and delete messages in the unified inbox (unibox).
---

# Unified inbox (unibox)

## Read

```bash
plusvibe-cli unibox list
plusvibe-cli unibox list --campaign-id <id> --lead user@example.com --preview
plusvibe-cli unibox others                          # mail that is not from a campaign
plusvibe-cli unibox unread-count
```

## Send

```bash
plusvibe-cli unibox compose \
  --to recipient@example.com \
  --subject "Following up" \
  --body "Hi there — checking in." \
  --campaign-id <id>

plusvibe-cli unibox reply \
  --reply-to-id <email-id> \
  --from sender@acme.com --to lead@example.com \
  --subject "Re: ..." --body "Thanks!"

plusvibe-cli unibox forward --email-id <id> --to colleague@acme.com --body "FYI"

plusvibe-cli unibox draft --to lead@example.com --subject "WIP" --body "..."
```

## Mark as read and delete

```bash
plusvibe-cli unibox mark-read <thread-id>
plusvibe-cli unibox delete-thread <thread-id>
plusvibe-cli unibox delete-message <message-id>
```
