---
description: List, add, import in bulk, update, change the status of, delete, and count the leads of a campaign.
---

# Leads

```bash
# List, filter, and page
plusvibe-cli lead list
plusvibe-cli lead list --campaign <id> --status active --page 2 --page-size 100

plusvibe-cli lead get user@example.com

# Add one lead
plusvibe-cli lead add <campaign-id> \
  --email user@example.com --first-name Jane --last-name Doe --company Acme \
  --var role=CTO --var industry=SaaS

# Import in bulk (CSV, JSON array, or NDJSON)
plusvibe-cli lead add <campaign-id> --file leads.csv
plusvibe-cli lead add <campaign-id> --file leads.json

# Update a lead and change its status
plusvibe-cli lead update user@example.com --company Acme2 --var tier=enterprise
plusvibe-cli lead status user@example.com --campaign <id> --status paused

# Delete one or more leads
plusvibe-cli lead delete --emails user1@example.com --emails user2@example.com

# Count the leads for each status
plusvibe-cli lead count --campaign <id>
```

## File format

The CLI knows these CSV columns and JSON keys: `email` (required), `first_name` or `firstName`, `last_name` or `lastName`, `company` or `company_name`. Each other column or field becomes a custom variable. A JSON file can be one array or newline-delimited JSON (NDJSON).

`--emails` and `--var` can occur more than one time in one command.
