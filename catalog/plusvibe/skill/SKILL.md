---
name: plusvibe-cli
description: >
  Go CLI for PlusVibe.ai, a cold-email outreach platform. Use when the user asks to manage workspaces, campaigns, leads, sending email accounts, or the unified inbox (unibox); to get campaign analytics; to import leads or accounts in bulk from CSV or JSON; or to send, reply to, or forward a message from the unibox. It authenticates with a PlusVibe API key. Triggers: "list plusvibe campaigns", "add lead to campaign", "pause campaign", "plusvibe analytics", "send email from unibox", "bulk import leads", "warmup status", "plusvibe workspace".
---

# plusvibe-cli

`plusvibe-cli` is a Go CLI for the PlusVibe.ai REST API (`https://api.plusvibe.ai/api/v1/*`). It covers workspaces, campaigns, leads, sending accounts, analytics, and the unified inbox.

To check the connection, run `plusvibe-cli auth status`. The output must be `OK — base URL https://api.plusvibe.ai reachable, api key valid`.

## Topics

Read a topic only when the task needs it.

- [Leads](references/leads.md): list, add, import, update, delete, and count leads.
- [Accounts](references/accounts.md): sending email accounts, warmup, bulk SMTP, and tags.
- [Unibox](references/unibox.md): read, compose, reply to, forward, and delete messages in the unified inbox.
- [Validate](references/validate.md): check spintax and email text on this machine, with no API key.
- [Setup](references/setup.md): log in, and find the files of the CLI.

## Global flags

Put a global flag before the subcommand.

| Flag | Meaning |
| --- | --- |
| `-k, --api-key <key>` | Overrides the saved API key for one command. |
| `-w, --workspace <id>` | Overrides the default workspace. |
| `--base-url <url>` | Overrides the saved base URL for one command. |
| `-o, --output table\|json` | `table` (default) is for people. `json` is for scripts. **Use `-o json` when you send the output to `jq`.** |
| `-j, --json` | Short form of `--output json`. |
| `-V, --verbose` | Writes the HTTP request and response details to stderr (also `PLUSVIBE_DEBUG=1`). |

These env vars override the config: `PLUSVIBE_API_KEY`, `PLUSVIBE_WORKSPACE`, `PLUSVIBE_BASE_URL`, `PLUSVIBE_CONFIG` (the path of the config file).

The CLI finds a credential in this order: **flag, env var, config file**. The other cli-tools use the same order.

## Command tree

```
plusvibe-cli auth          login | status | logout | show
plusvibe-cli config        show | path
plusvibe-cli workspace     list | add | use <id>
plusvibe-cli campaign      list | get <id> | create | update <id> |
                           delete <id> | activate <id> | pause <id> |
                           subsequence create <campaign-id>
plusvibe-cli lead          list | get <email> | add <campaign-id> |
                           delete | update <email> | status <email> | count
plusvibe-cli email-account list | status <email> | vitals <domain> |
                           delete <email> | warmup (enable|pause|stats) |
                           bulk (add|update) | tags
plusvibe-cli analytics     summary | stats | all
plusvibe-cli unibox        list | others | unread-count | reply | forward |
                           compose | mark-read <thread-id> | draft |
                           delete-thread <thread-id> | delete-message <id>
plusvibe-cli validate      spintax [text] | email [body]
```

Aliases: `workspace` is `ws`, and `email-account` is `ea`.

## Select a workspace

```bash
plusvibe-cli workspace list                # table for people
plusvibe-cli -j workspace list             # JSON for scripts
plusvibe-cli workspace add --name "New"    # create
plusvibe-cli workspace use <workspace-id>  # save as the default
```

Most commands need a workspace. Give it with the `-w` flag, `PLUSVIBE_WORKSPACE`, or `workspace use`.

## Manage campaigns

```bash
plusvibe-cli campaign list                              # default table
plusvibe-cli campaign list --status ACTIVE
plusvibe-cli campaign get <campaign-id>
plusvibe-cli campaign create --name "Q2 outbound"
plusvibe-cli campaign activate <campaign-id>
plusvibe-cli campaign pause <campaign-id>
plusvibe-cli campaign update <campaign-id> --name "Renamed"
plusvibe-cli campaign delete <campaign-id>              # archives by default
plusvibe-cli campaign delete <campaign-id> --archive=false  # permanent

plusvibe-cli campaign subsequence create <campaign-id> --name "Step 2"
```

## Get analytics

```bash
plusvibe-cli analytics summary --campaign-id <id>
plusvibe-cli analytics stats --campaign-id <id> --start-date 2026-04-01 --end-date 2026-05-01
plusvibe-cli analytics all                          # totals of all campaigns
plusvibe-cli -j analytics stats --campaign-id <id>  # JSON for scripts
```

## Output

- **`table` (default)**: aligned columns for a list, and labeled key and value lines for one record.
- **`-o json` (or `-j`)**: the API response, with indents. **Use it for all output that another tool reads.** A list is usually `{ "leads": [...], "totalCount": N }` or a bare JSON array. When you are not sure of the shape, look at it with `--verbose`.

## Common tasks

**Find the active campaigns and their reply rates.**
```bash
plusvibe-cli -j campaign list --status ACTIVE \
  | jq -r '.[].id' \
  | while read id; do
      plusvibe-cli -j analytics stats --campaign-id "$id" \
        | jq -r '[.campaign_name, .total_sent, .reply_rate] | @tsv'
    done
```

**Import leads in bulk from a CSV file.**
```bash
plusvibe-cli lead add <campaign-id> --file ./leads.csv
plusvibe-cli lead count --campaign <campaign-id>   # confirm
```

**Find the unread mail in the unibox.**
```bash
plusvibe-cli -j unibox list --preview \
  | jq -r '.[] | select(.is_read == false) | "\(._id)\t\(.from)\t\(.subject)"'
```

## Important behaviors

- **Most calls need a workspace.** Always run `workspace use <id>` or give `-w`. Else a command fails with "no workspace configured".
- **The only auth is an API key.** There is no OAuth. The CLI sends the key in the `X-API-Key` header.
- **`campaign delete` archives by default.** To delete permanently, give `--archive=false`.
- **Flags for bulk add and update**: you can use `--emails` and `--tags` more than one time (`--emails a@x.com --emails b@x.com`). `--var` for custom lead variables is the same.
- **CSV header names are flexible.** `first_name` and `firstName` both work.
- **The server checks all addresses**, not the CLI. This is different from inbox-cli. Bad input gives an HTTP 400 with the API error body.
- **`-v` is `--version`**, not verbose. For HTTP traces, use `--verbose`, `-V`, or `PLUSVIBE_DEBUG=1`.

These commands change data or send mail: `create`, `update`, `delete`, `activate`, `pause`, `add`, `status`, `warmup enable`, `warmup pause`, `bulk`, `tags`, `compose`, `reply`, `forward`, `draft`, `mark-read`, `delete-thread`, and `delete-message`.

For the exact flags of a command, run `plusvibe-cli <command> --help`.
