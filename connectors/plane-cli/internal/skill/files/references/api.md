---
description: Send a raw request to any Plane API path when no command fits.
---

# Raw requests

`plane-cli api <METHOD> <path>` sends any request to the Plane API. Use it only when no command fits. Run `plane-cli skills commands` first.

```
plane-cli api GET 'workspaces/{workspace}/projects/'
plane-cli api GET /api/v1/workspaces/{workspace}/projects/ --all
plane-cli api PATCH 'workspaces/{workspace}/work-items/ENG-12/' -d '{"priority":"high"}'
plane-cli api GET 'workspaces/{workspace}/members/' -q per_page=100
```

- A path with no `/api/` prefix gets `/api/v2/`.
- The CLI fills `{workspace}` or `{slug}`, and `{project}` or `{project_id}`, from the settings in use and from `-w` and `-p`.
- `-d` takes JSON, `@file`, or `-` for stdin. `-q key=value` adds a query parameter.
- `--all` and `--max N` follow the pages of a GET list.
- Put the path in single quotes when it has `{` or `}`.

## The v1 and the v2 API

- The CLI uses the v2 API where it exists, and the v1 API for the resources that only v1 has.
- The v1 endpoints need UUIDs. The commands find the UUIDs for you, but `api` does not. Get a UUID with a command first, for example `plane-cli wi get ENG-12 -j`.
- The API reference is at <https://developers.plane.so/api-reference/introduction>.

## Errors

- The v2 errors use RFC 9457 (`code`, `detail`, and the field `errors`). The CLI prints them.
- On 429, the CLI waits for `Retry-After` and tries again.
- Add `-V` to print the HTTP details to stderr.
