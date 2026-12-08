---
description: Submit an async task, wait until it is ready, and get its result, or call the live form of the same endpoint.
---

# Async tasks

The groups with tasks use this sequence: `task post`, then `task ready` (poll), then `task get <variant> <id>`.

```bash
# 1. Submit
data-for-seo-cli serp google organic task post \
    --body '[{"keyword":"machine learning","location_code":2840,"language_code":"en"}]'
# The task id is in tasks[].id

# 2. Poll until the task is complete (low cost)
data-for-seo-cli serp google organic task ready

# 3. Get the result
data-for-seo-cli serp google organic task get --variant advanced --id <id>
```

Each endpoint has its own variants, usually `regular`, `advanced`, and `html`. `data-for-seo-cli <…> task get --help` lists the variants that it accepts.

## Live form

The live (synchronous) form of the same endpoint costs more and gives the result in the response:

```bash
data-for-seo-cli serp google organic live --variant advanced \
    --body '[{"keyword":"machine learning","location_code":2840,"language_code":"en"}]'
```

These groups have only live endpoints, and no task endpoints: `labs`, `backlinks`, `domain`, `content`, and some `ai` subcommands.
