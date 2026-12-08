---
name: notion-cli
description: >
  Notion CLI tool and event source. Use when the user wants to search Notion pages, or to start a job
  when a page or a database changes in Notion.
  Triggers: "search notion", "notion pages", "watch notion", "when a notion page changes".
---

# notion-cli — Notion CLI

Go CLI for the Notion API. Binary: `notion-cli`. It reads only the pages and databases that the user shares with the integration.

Run `notion-cli skills commands` to see all commands. Add a command path to see its flags, for example `notion-cli skills commands pages search`.

## Auth

In Trebi (`TREBI_STATE_DIR` is set), the secret comes only from the "Integration secret" input (`NOTION_TOKEN`) of the connection. `--token` and `auth set` fail in Trebi mode. Change the secret in the Trebi connection settings.

<!-- standalone -->

The order on its own: the `--token` flag, then `NOTION_TOKEN`, then the nearest `.env` from the current folder up, then `~/.cli-tools/notion-cli/config.json`. `auth set` saves the secret to that file:

```bash
notion-cli auth set secret_xxx
```

<!-- /standalone -->

To check the secret, `auth show` shows the masked secret and its source, and `auth test` calls `GET /v1/users/me`:

```bash
notion-cli auth show
notion-cli auth test
```

## Find pages

`pages search` finds the pages that are shared with the integration, newest edit first. `--query` (`-q`) keeps the pages with the text in the title. `--limit` sets the maximum number, from 1 to 100 (the default is 20). Put `--json` (`-j`) before the command to get JSON.

```bash
notion-cli pages search
notion-cli pages search --query "plan"
notion-cli --json pages search --limit 5
```

In Trebi, Trebi runs `notion-cli serve` for the events. A job does not run it.

## Events

Switch on "Watch this workspace" in Trebi to get these events:

- `page`: a page changed. `data` has `page_id`, `title`, `url`, `change`, `database_id`, and `last_edited_time`.
- `database`: a database changed. `data` has `database_id`, `title`, `url`, and `change`.

The room of an event is the database of the page, or `workspace`. The event text is the title.

With a Trebi Cloud link, Notion sends the changes live. The user adds a webhook subscription in the Notion integration settings and pastes a code from Trebi into Notion. Without a link, Trebi checks Notion for edited pages every 5 minutes. A poll gives only `page` events, with `change` set to `edited`.

A switch between live and poll can send the same change again with another event id. A job that must run once for each change checks `page_id` and `last_edited_time`.
