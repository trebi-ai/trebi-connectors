---
name: vitally-cli
description: >
  Go CLI for the Vitally (vitally.io) customer-success REST API (paths under /resources/*). Use to list, read, create, update, and delete accounts, users, organizations, conversations, notes, tasks, projects, meetings, NPS responses, and custom objects and their instances; to find admins and custom-survey responses and questions; to link tasks to projects and accounts or organizations to instances; and to run concurrent bulk delete, create, and update on the client (Vitally has no bulk endpoint). It authenticates with one API key through HTTP Basic auth (the key is the username, and the password is empty). It supports the US (subdomain) and EU data centers. Triggers: "vitally", "vitally accounts", "vitally users", "vitally health score", "create vitally note", "vitally task", "vitally nps", "vitally custom object", "bulk delete vitally", "vitally bulk", "list vitally accounts", "vitally project", "vitally meeting", "vitally survey responses", "vitally admin".
---

# vitally-cli

`vitally-cli` is a Go CLI (`urfave/cli/v3`) for the Vitally customer-success REST API. The output is a table by default. For JSON, use `-o json` or `-j`. API reference: <https://docs.vitally.io/en/collections/10410457-rest-api>.

<!-- standalone -->
Build: `scripts/build.sh` writes `build/vitally-cli`.
<!-- /standalone -->

## Topics

Read a topic only when the task needs it.

- [Resources](references/resources.md): the commands and flags of each noun: `account`, `user`, `organization`, `conversation`, `note`, `task`, `project`, `meeting`, `nps`, `custom-object`, `survey`, and `admin`. Read it before you use a noun.
- [Bulk](references/bulk.md): concurrent delete, create, and update of many records, with a dry run.

## Auth

Vitally uses one API key, with **HTTP Basic auth**: the key is the username, and the password is empty (`Authorization: Basic base64(<key>:)`). To get the key in Vitally, go to Settings → Operations → Integrations and turn on "Vitally REST API". In Trebi, the connection gives `VITALLY_API_KEY`, and `VITALLY_SUBDOMAIN` and `VITALLY_DATA_CENTER` are optional.

The endpoint depends on the data center. `config.BaseURL()` finds it:

- US (default): `https://<subdomain>.rest.vitally.io`. It needs `--subdomain`.
- EU: `https://rest.vitally-eu.io`. Set `--data-center eu`.
- `--base-url` overrides both.

Commands:

- `vitally-cli auth status`: checks that the key gets to the API.
- `vitally-cli auth show`: shows the endpoint and the key, with the key hidden.
<!-- standalone -->
- `vitally-cli auth login`: asks for the data center, the subdomain, and the key. You can also give `--api-key`/`-k`, `--subdomain`, `--data-center`, and `--base-url`. It saves them to `~/.cli-tools/vitally-cli/config.toml` (mode 0600).
- `vitally-cli auth logout`: deletes the config file.
<!-- /standalone -->

The CLI finds a value in this order: the flag, then the env var (`VITALLY_API_KEY`, `VITALLY_SUBDOMAIN`, `VITALLY_DATA_CENTER`, `VITALLY_BASE_URL`), then the config. `VITALLY_CONFIG` overrides the path of the config. `VITALLY_DEBUG=1` is the same as `-V`.

## Conventions

- Most `:id` arguments accept the Vitally id **or** your `externalId`. To use the `externalId` of a note or a task, also give `--source <integration>`.
- An update is a **PUT**. Traits: use `--trait key=value` one or more times (the CLI finds numbers and booleans). `--trait-null key` or an empty value removes a trait. `--traits-json '{…}'` gives full control.
- Pages use a cursor: `--limit` (max 100), `--from <cursor>`, `--sort-by createdAt|updatedAt`. `--all` gets each page (when `--limit` is more than 0, it is the upper limit).
- `delete` is permanent for accounts and organizations. For tasks, `delete` archives.
- **A user delete is scheduled. It is not immediate.** Vitally answers `DELETE /resources/users/:id` with `204 No Content` when it accepts the request, but you can still read the user. `user get <id>` still returns it, and its `updatedAt` changes to the time of the call. The Vitally UI then shows a banner: "This user was marked to be deleted on <date>." Vitally removes the user at that date. Thus a `204`, a `✓` from this CLI, or an `ok` count from `bulk delete` all mean "marked", never "gone".
- **The REST API does not show the delete marker.** A marked user gives the same payload as all other users: no `deletedAt`, no `deleteOn`, and no status field. Only the UI shows the banner. To check a batch from the API, compare `updatedAt` with the time of the deletes. This is only an approximate check, because a trait sync also changes `updatedAt`.

## Common tasks

```bash
vitally-cli -j account list --status active --all
vitally-cli account health-scores <account-id>
vitally-cli note create --account-id <id> --note "<p>Call notes</p>" --note-date <timestamp>
vitally-cli task update <task-id> --account-id <dest>      # move a task to another account
vitally-cli account bulk delete id1 id2 --dry-run
```

## Notes for agents

- Use `-j` and send the output to `jq` for structured reads.
- For a bulk run that deletes data, do a `--dry-run` first. Then run it again without `--dry-run`.
- The rate limit is 1000 requests each minute, and a write counts as more than one request. On a large run, keep `--concurrency` low.
