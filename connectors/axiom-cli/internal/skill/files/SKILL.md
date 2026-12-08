---
name: axiom-cli
description: >
  Axiom (axiom.co) REST API CLI. Use when the user wants to query Axiom logs/traces with APL,
  inspect datasets, fields, monitors, monitor history, notifiers, annotations, dashboards, views,
  saved queries, virtual fields, orgs, users, tokens, or ingest events.
  Triggers: "query axiom", "axiom apl", "list axiom datasets", "axiom monitors", "axiom monitor history",
  "axiom annotations", "axiom dashboards", "ingest into axiom", "axiom whoami", "axiom tokens".
---

# axiom-cli — Axiom REST API CLI

`axiom-cli` calls the Axiom REST API. Each command prints the JSON of the response, pretty-printed. Binary: `axiom-cli`. Source: `connectors/axiom-cli` in `trebi-connectors`.

<!-- standalone -->

Build: `scripts/build.sh` → `build/axiom-cli`.

<!-- /standalone -->

Run `axiom-cli skills commands` to see all commands. Add a command path to see its flags, for example `axiom-cli skills commands query apl`.

## Auth

In Trebi, the connection inputs give the token ("API token", `AXIOM_TOKEN`) and the org id ("Organization ID", `AXIOM_ORG_ID`). Trebi mode ignores the config file.

```bash
axiom-cli auth status     # shows the source (flag, env, or file) and the masked token, and calls /v2/datasets to check it
axiom-cli auth show       # prints the config file with the token masked
```

<!-- standalone -->

Outside Trebi, the token comes from the `--token` flag, then the `AXIOM_TOKEN` env, then `~/.cli-tools/axiom-cli/config.json`. The org id is necessary for a personal token (`xapt-...`). It comes from `--org-id`, then `AXIOM_ORG_ID`, then the config file. Put these flags before the command.

```bash
axiom-cli auth set --token xaat-XXXX [--org-id ID] [--api-url URL]   # writes ~/.cli-tools/axiom-cli/config.json (0600)
axiom-cli auth clear      # removes the config file
```

In Trebi, `--token`, `--org-id`, and `--api-url` fail with "Trebi sets this value". `auth set` and `auth clear` fail with "Set this value in Trebi".

<!-- /standalone -->

## Query with APL

APL is the main query tool. Give the query as one argument in quotes, after all flags. The CLI ignores a flag that comes after the query. A time is RFC 3339 or relative (`now-1h`).

```bash
axiom-cli query apl --start now-1d 'sling-production | summarize count() by bin(_time, 1h)'
axiom-cli query apl "['sling-production'] | where ['data']['lvl'] == 'error' | order by _time desc | limit 100"
```

For the rules of APL, map fields, legacy and batch queries, the output, and the pages, read [queries](references/apl.md).

## Datasets, fields, tags, metrics

```bash
axiom-cli datasets list
axiom-cli datasets get --id my-dataset
axiom-cli datasets create --body '{"name":"foo","description":"..."}'
axiom-cli datasets update --id my-dataset --body @patch.json
axiom-cli datasets delete --id my-dataset
axiom-cli datasets trim   --name my-dataset --max-duration 24h
axiom-cli datasets vacuum --name my-dataset

axiom-cli datasets fields list   --dataset my-dataset
axiom-cli datasets fields get    --dataset my-dataset --field _time
axiom-cli datasets fields update --dataset my-dataset --field _time --body @patch.json

axiom-cli datasets map-fields list   --dataset my-dataset
axiom-cli datasets map-fields create --dataset my-dataset --body @mf.json
axiom-cli datasets map-fields update --dataset my-dataset --body @mf.json
axiom-cli datasets map-fields delete --dataset my-dataset --name attrs

axiom-cli datasets tags list                # /v1/datasets/_tags
axiom-cli datasets tags values
axiom-cli datasets tags metrics
axiom-cli datasets tags metric-tags
axiom-cli datasets tags metric-tag-values
```

## Monitors and history

```bash
axiom-cli monitors list
axiom-cli monitors get    --id mon-123
axiom-cli monitors create --body @monitor.json
axiom-cli monitors update --id mon-123 --body @patch.json
axiom-cli monitors delete --id mon-123
axiom-cli monitors history --id mon-123 \
    --startTime 2026-05-01T00:00:00Z --endTime 2026-05-06T00:00:00Z
```

## Annotations, notifiers, dashboards, views, saved queries

```bash
axiom-cli annotations list --datasets my-dataset --start 2026-05-01T00:00:00Z --end 2026-05-06T00:00:00Z
axiom-cli annotations create --body @annotation.json
axiom-cli annotations get|create|update|delete --id <id> [--body @a.json]

axiom-cli dashboards list
axiom-cli notifiers     list|get|create|update|delete [--id <id>] [--body @n.json]
axiom-cli dashboards    list|get|create|update|delete [--id <id>] [--body @d.json]
axiom-cli views         list|get|create|update|delete [--id <id>] [--body @v.json]
axiom-cli starred       list|get|create|update|delete [--id <id>] [--body @s.json]   # saved queries
axiom-cli virtual-fields list|get|create|update|delete [--id <id>] [--body @v.json]
```

A `--body` is inline JSON, `@file`, or `-` for stdin.

## Ingest

```bash
axiom-cli ingest --file events.ndjson my-dataset
```

For CSV, stdin, the time field, and the form of `--body`, read [ingest and request bodies](references/ingest.md).

## Org, users, and tokens

`orgs`, `users`, `tokens`, `groups`, and `roles` manage the access to Axiom. Read [org, users, and tokens](references/admin.md).

## In a Trebi run

The connection polls the history of each monitor and sends `state.changed` when a monitor triggers and `state.recovered` when it resolves. The room is the monitor. Read [Trebi events](references/trebi.md).
