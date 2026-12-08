---
description: List the attachments of an email and download one or all of them.
---

# Attachments

```bash
# List the attachments of an email
inbox-cli attachment list <email-id>

# Download. The default is the original file name in the current folder
inbox-cli attachment download <email-id> <attachment-id>
inbox-cli attachment download <email-id> <attachment-id> --out /tmp/foo.pdf
inbox-cli attachment download <email-id> <attachment-id> --out -    # to stdout

# Download all attachments of an email
for id in $(inbox-cli -o json attachment list <email-id> | jq -r '.[].id'); do
  inbox-cli attachment download <email-id> "$id"
done
```

To send an attachment, use `--attach <path>` on `email send`. See [Sending](sending.md).

After `email delete`, the attachments of the email are gone from R2.
