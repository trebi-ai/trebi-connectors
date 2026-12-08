---
description: Give the JSON body of a request with --body, and test a body in the free sandbox before you spend credits.
---

# Requests

## Give the body with `--body`

A DataForSEO endpoint accepts a **JSON array** body, with one task in each element, also for one task. Each endpoint has too many parameters to make flags for them. Thus the CLI sends the body as it is, from `--body`:

```bash
--body '[{"keyword":"hello","location_code":2840,"language_code":"en"}]'   # inline
--body @./task.json                                                         # file
--body -                                                                    # stdin
```

The CLI checks that the body is valid JSON before it sends it. The schema of each endpoint is at `https://docs.dataforseo.com/v3/<group>/<endpoint>/`.

## Test a body in the sandbox

`--sandbox` (or `DATAFORSEO_SANDBOX=1`) changes `api.dataforseo.com` to `sandbox.dataforseo.com`. The auth, the paths, and the schema are the same. The sandbox is free, gives dummy data, and costs $0. Use it to get the body correct before you spend credits.

```bash
data-for-seo-cli --sandbox serp google organic live --variant advanced \
    --body '[{"keyword":"hello","location_code":2840,"language_code":"en"}]'
```
