---
description: Send events to a dataset from a file or stdin, and give a request body with --body.
---

# Ingest and request bodies

## Ingest

`ingest` sends events to a dataset. Put the flags before the dataset name, because the CLI ignores a flag after it. `ingest` finds the content type from the file extension: `.ndjson` or `.jsonl` is NDJSON, `.csv` is CSV, and each other file is JSON.

```bash
axiom-cli ingest --file events.ndjson my-dataset
axiom-cli ingest --file events.csv --csv-fields "time,level,msg" --csv-delimiter , my-dataset
echo '{"_time":"2026-05-06T00:00:00Z","level":"info","msg":"hello"}' \
    | axiom-cli ingest --file - my-dataset
```

Optional flags:

```bash
axiom-cli ingest --file ev.json \
    --content-type application/json \
    --timestamp-field _time \
    --timestamp-format 2006-01-02T15:04:05Z \
    --event-labels '{"service":"api"}' \
    my-dataset
```

## Request bodies (`--body`)

Each `create` and `update` command takes `--body` in three forms:

- inline JSON: `--body '{"name":"foo"}'`
- a file: `--body @./payload.json`
- stdin: `--body -`

The CLI checks that the body is JSON before it sends it. The CLI does not know the fields of each body. For the required fields, read `https://axiom.co/docs/restapi/endpoints/<endpoint>`.
