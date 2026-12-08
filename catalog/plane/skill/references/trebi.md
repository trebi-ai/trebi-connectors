---
description: The events that a Plane connection sends to Trebi, their data, and the read-only operations search, get, and list.
---

# Trebi events and operations

A Plane connection in Trebi checks Plane each `PLANE_POLL_INTERVAL` (default 60s) and sends one event for each change. Trebi starts the connector (`plane-cli serve`). Do not start it yourself.

## Scope

- The Projects input (`PLANE_PROJECTS`) sets the scope, for example `acme/*, beta/ENG`. `*` or a slug alone is all projects of the workspace.
- The key (`PLANE_API_KEY`) works only in the workspace that made it. So one connection watches one workspace.
- The room of an event is `<workspace>/<project identifier>`, for example `acme/ENG`. A customer event has the workspace slug as its room.
- The sender is the member who made the change. A Plane system user has `bot: true`.

## Event types

| Type | When |
|---|---|
| `work_item.created` | A new work item |
| `work_item.updated` | A field of a work item changed |
| `work_item.state_changed` | A work item moved to another state |
| `comment.created` | A new comment on a work item |
| `intake.created` | A new intake item |
| `intake.accepted` | An intake item became a work item |
| `intake.declined` | A person declined an intake item |
| `intake.duplicate` | A person marked an intake item as a duplicate |
| `intake.snoozed` | A person snoozed an intake item |
| `customer.updated` | A person added or changed a customer |

## Event data

- `data` has `workspace`, `project`, `work_item_id`, `identifier` (`ENG-42`), `name`, `url`, `state`, `state_group`, `labels`, and `priority`. It also has the change: `field`, `old`, and `new`.
- `work_item.updated` also has `changes` (all changed fields).
- `work_item.state_changed` also has `old_state_group`.
- An intake event has `intake_id` and `status` (`pending`, `accepted`, `declined`, `snoozed`, or `duplicate`). A move back to pending sends no event.
- A comment event has `comment` and `comment_id`.
- A work item that waits in intake sends only intake events, until a person accepts it.

## Limits

- The first start saves the current state and sends nothing. A restart sends no old event again.
- A comment does not change `updated_at`. So each check reads the comments of at most 10 work items that changed in the last 3 days.
- A delete or an archive sends no event.
- The connector checks customers only for a workspace with `*`.

## Operations

The operations are read-only. Each one takes JSON on stdin and prints JSON on stdout. Trebi runs them as `plane-op <name>`.

| Operation | Input | Output |
|---|---|---|
| `search` | `query` (required), `project`, `limit` | The key, the name, and the link of each match |
| `get` | `key` (required), for example `ENG-42` | One work item with its state, labels, and assignees |
| `list` | `project` (required), `state_group`, `label`, `limit` | The work items of one project. The newest change comes first. |

```
echo '{"query":"login bug","project":"ENG"}' | plane-op search
echo '{"key":"ENG-42"}' | plane-op get
echo '{"project":"ENG","state_group":"started","label":"agent","limit":20}' | plane-op list
```

- Each input also takes `workspace`. The default is the first workspace of the connection.
- A project outside `PLANE_PROJECTS` is an error.
- `plane-op get` is the same as `plane-cli op get`.

<!-- standalone -->

## Outside Trebi

- `plane-cli serve` speaks trebi-connector/1 on stdin and stdout. `--projects` sets the scope, and `--interval` sets the time between two checks.
- Outside Trebi, each workspace uses its `[workspaces.<slug>]` key, or `PLANE_API_KEY`.
- The state file is `plane-state.json` in `TREBI_STATE_DIR`. It keeps the cursors.
- `plane-cli serve --sandbox` runs against a fake Plane in the process, with one change each second.
- `scripts/build.sh` also writes `plane-op`, a copy of the program. Trebi does not let an operation program also be a run command.
- The catalog entry is `catalog/plane`. Check it from the repository root with `scripts/validate.sh --conformance plane`.

<!-- /standalone -->
