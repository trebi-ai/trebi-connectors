---
description: List, check, and delete sending email accounts, and manage warmup, bulk SMTP accounts, and tags.
---

# Sending email accounts

`ea` is the alias of `email-account`.

```bash
plusvibe-cli email-account list
plusvibe-cli ea list --tags "warm,senior"
plusvibe-cli ea status sender@acme.com
plusvibe-cli ea vitals acme.com              # SPF/DKIM/DMARC report
plusvibe-cli ea delete sender@acme.com
```

## Warmup

```bash
plusvibe-cli ea warmup enable sender@acme.com
plusvibe-cli ea warmup pause sender@acme.com
plusvibe-cli ea warmup stats sender@acme.com --start-date 2026-04-01 --end-date 2026-05-01
```

## Add and update SMTP accounts in bulk

```bash
plusvibe-cli ea bulk add --file smtp_accounts.csv
plusvibe-cli ea bulk update --file smtp_updates.csv
```

## Tags

```bash
plusvibe-cli ea tags --emails a@x.com --emails b@x.com --action add --tags warm --tags vip
plusvibe-cli ea tags --emails a@x.com --action remove --tags cold
```

`--emails` and `--tags` can occur more than one time in one command.
