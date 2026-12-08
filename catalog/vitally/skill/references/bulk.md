---
description: Delete, create, or update many records at the same time on the client, with a dry run and an error summary.
---

# Bulk (concurrent, on the client)

Vitally has no bulk endpoint. Thus `bulk` sends one request for each item through a pool of workers. Use it as `<noun> bulk {delete|create|update}` or as `custom-object instances bulk delete <custom-object-id>`.

## Inputs

The CLI finds the kind of input:

- Ids as arguments.
- `--ids a,b,c`.
- `--ids-file`: one id on each line, or a CSV file with an `id` column.
- `--json-file` (`-` for stdin): a JSON array of ids (delete) or of objects (create and update). An object for update needs an `id`.

## Options and result

- `--concurrency`/`-c N` (default 5).
- `--dry-run`: makes no calls.
- `--continue-on-error` (default) or `--stop-on-error`.
- The CLI shows a summary `{ok, failed, errors[]}`, and the progress of each item on stderr. The exit code is not zero when an item failed.

For a user, `ok` means "marked for delete", not "gone". See "Conventions" in the guide.

## Examples

```bash
vitally-cli account bulk delete id1 id2 id3 --concurrency 10
echo '["a","b"]' | vitally-cli account bulk delete --json-file - --dry-run
vitally-cli custom-object instances bulk delete <co-id> --ids-file ids.csv
vitally-cli account bulk update --json-file updates.json   # each object needs "id"
```

For a bulk run that deletes data, do a `--dry-run` first. The rate limit is 1000 requests each minute, and a write counts as more than one request. On a large run, keep `--concurrency` low.
