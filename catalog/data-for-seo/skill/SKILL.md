---
name: data-for-seo-cli
description: >
  DataForSEO REST API CLI (https://docs.dataforseo.com/v3/). Use when the user asks for SERP results, keyword research, backlink analysis, on-page SEO audits, domain technology lookups, content sentiment, merchant or Amazon product data, app-store data, business listings or reviews, or LLM optimization (LLM responses, LLM mentions). Triggers: "dataforseo", "serp google", "keyword search volume", "backlinks for domain", "on-page audit", "amazon asin", "trustpilot reviews", "google my business reviews", "llm mentions", "dfs labs".
---

# data-for-seo-cli

`data-for-seo-cli` is a Go CLI for the DataForSEO v3 REST API. The output is pretty-printed JSON.

## Topics

Read a topic only when the task needs it.

- [Requests](references/requests.md): write the `--body` of a request, and test a body in the free sandbox. Read it before your first request.
- [Tasks](references/tasks.md): submit a task, wait for it, and get the result, or use the live form of the same endpoint.
- [Examples](references/examples.md): one example for each group: SERP, keywords, Labs, backlinks, OnPage, domain, content, merchant, app, business, AI, and account.

## Auth

DataForSEO uses HTTP Basic auth with `api_login` (email) and `api_password` from the dashboard. In Trebi, the connection gives `DATAFORSEO_LOGIN` and `DATAFORSEO_PASSWORD`.

The CLI finds the credentials in this order: the `--login`/`--password` flags, then the `DATAFORSEO_LOGIN`/`DATAFORSEO_PASSWORD` env vars, then `~/.cli-tools/data-for-seo-cli/config.json`.

```bash
data-for-seo-cli auth status                                          # checks the login against /v3/appendix/user_data
data-for-seo-cli auth show                                            # the config, with the password masked
data-for-seo-cli whoami                                               # all account info (balance, rates, quotas)
```

<!-- standalone -->
```bash
data-for-seo-cli auth set --login you@example.com --password XXXX [--api-url URL]
data-for-seo-cli auth clear                                           # deletes the config file
```
<!-- /standalone -->

## Global flags

| Flag | Env | Purpose |
| --- | --- | --- |
| `--login` | `DATAFORSEO_LOGIN` | api_login (email) |
| `--password` | `DATAFORSEO_PASSWORD` | api_password |
| `--api-url` | `DATAFORSEO_API_URL` | the base URL (default `https://api.dataforseo.com/v3`) |
| `--sandbox` | `DATAFORSEO_SANDBOX` | changes the host to `sandbox.dataforseo.com` (free dummy data, the same schema) |
| `--compact` | — | JSON output on one line |

## Command tree

```
data-for-seo-cli auth        set | status | show | clear
data-for-seo-cli whoami                                     # short form of appendix user-data
data-for-seo-cli appendix    user-data | status | errors | api-errors | id-list |
                             tasks-fixed | sandbox | ai-optimized-response | webhook-resend
data-for-seo-cli serp        <engine> <feature> live|task     (google, bing, youtube, baidu, yahoo, seznam, naver)
                             <engine> locations [--country XX] | languages
data-for-seo-cli ai          llm-responses <provider> live|task
                             llm-scraper <provider> live|task
                             ai-keyword-data keywords-search-volume
                             llm-mentions <action>            (live only)
data-for-seo-cli keywords    google-ads | bing | google-trends | dataforseo-trends |
                             clickstream-data — each <endpoint> live|task
data-for-seo-cli labs        google | amazon | google-play | app-store — each <endpoint> (all live)
data-for-seo-cli backlinks   summary | history | backlinks | anchors | bulk-* | timeseries-* | ...
data-for-seo-cli onpage      task-post | tasks-ready | force-stop |
                             summary | pages | resources | links | lighthouse | ... |
                             instant-pages | page-screenshot
data-for-seo-cli domain      technologies <endpoint> | whois overview
data-for-seo-cli content     search | summary | sentiment-analysis | phrase-trends | ...
data-for-seo-cli merchant    google <noun> task | amazon <noun> task
data-for-seo-cli app         google <action> task|live | apple <action> task|live
data-for-seo-cli business    listings <endpoint> | google <endpoint> task|live |
                             trustpilot <noun> task | tripadvisor <noun> task | social-media <platform>
```

The `--help` of each command lists its subcommands. To find a command, run `data-for-seo-cli <group> --help`.

## Output

The output is pretty-printed JSON by default. Add `--compact` for one line. To get data from the nested `tasks[].result[]` shape, send the output to `jq`:

```bash
data-for-seo-cli serp google organic live --variant advanced --body @body.json \
    | jq '.tasks[].result[].items[] | {title, url, rank_absolute}'
```

## Common gotchas

- **The body is always a JSON array**, also for one task: `[{...}]`, not `{...}`. The CLI does not add the array.
- **`status_code` is not the HTTP status.** DataForSEO returns its own `status_code` (for example `20000` for ok). An HTTP 200 with `tasks[].status_code: 40000+` means that the task itself failed. To see why, use `jq '.tasks[].status_message'`.
- **The CLI does not page.** Use the `limit` and `offset` fields in the request body, and submit again with the next offset.
- **The config file keeps the credentials as plain text** in `~/.cli-tools/data-for-seo-cli/config.json` (mode 0600). On a shared machine, use env vars.
- **Each engine has its own locations and languages**: `data-for-seo-cli serp google locations` is not the same as `data-for-seo-cli keywords google-ads locations`. Use the helper subcommands of each group.

<!-- standalone -->
## Where things live

- Build script: `scripts/build.sh` writes `build/data-for-seo-cli`.
- Config file: `~/.cli-tools/data-for-seo-cli/config.json` (chmod 600).
- Auth code: `cmd/auth.go`.
- Subcommand files: `cmd/{serp,ai,keywords,labs,backlinks,onpage,domain,content,merchant,app,business,appendix,whoami}.go`.
<!-- /standalone -->
