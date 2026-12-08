---
description: Run APL, legacy, and batch queries, read map fields, use time ranges, and read the output and the pages.
---

# Queries

APL is the main query tool. Give the query as one argument in quotes, after all flags. The CLI ignores a flag that comes after the query.

```bash
axiom-cli query apl --start 2026-05-01T00:00:00Z --end 2026-05-06T00:00:00Z \
    'sling-production | summarize count() by bin(_time, 1h)'

axiom-cli query apl "['sling-production'] | where data contains '<exec-id>' | order by _time desc | limit 100"
axiom-cli query apl --format tabular '<APL>'   # the default; or --format legacy
axiom-cli query apl --no-cache '<APL>'
axiom-cli query apl --cursor <c> --include-cursor '<APL>'
```

## Rules of APL

- Put a dataset name with dots or dashes in quotes and brackets: `['sling-production-frontend']`.
- A time is RFC 3339 or relative (`now-1h`, `now-7d`).
- A field of type `map` has keys. Use brackets to read a key: `where ['data']['lvl'] == "error"` (the form of Axiom) or `where data['lvl'] == 'error'`. Use `tostring(...)` when the compare needs a string. `data.lvl == 'error'` does **not** work.
- `axiom-cli datasets fields list --dataset <name>` shows which fields are maps.
- `data contains '<substring>'` finds a substring in the full map, with no cast.

## Legacy and batch queries

Both take the query body with `--body` (inline JSON, `@file`, or `-` for stdin):

```bash
axiom-cli query legacy --dataset my-dataset --body @query.json
axiom-cli query batch --body @batch.json
```

## Output

Each command prints JSON, pretty-printed. Put `--compact` before the command for one line, or pipe the output through `jq -c`.

```bash
axiom-cli datasets list | jq '.[].name'
axiom-cli datasets list | jq -c '.[]' >> datasets.ndjson
axiom-cli --compact datasets list
```

## Pages

The CLI does not get the next pages itself. Give `--cursor` (and `--limit` where the command has it). Then run the command again with the next cursor from the response.
