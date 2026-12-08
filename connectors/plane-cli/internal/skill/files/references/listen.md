---
description: Print the changes in Plane as JSON lines, by poll or through a webhook tunnel.
standalone: true
---

# Listen to changes

`plane-cli listen` prints one JSON line for each event on stdout until you stop it (Ctrl-C). Status lines go to stderr. Plane has no streaming API, so `listen` has two modes.

In Trebi, do not use `listen`. The connection sends the events. Read [Trebi events and operations](trebi.md).

## Poll (the default)

```
plane-cli listen -p ENG
plane-cli listen -p ENG --activities | jq -c '{event,key,changes:.previous_attributes}'
plane-cli listen -p ENG --since 1h --interval 30s
```

- Each `--interval` (default 15s), the CLI lists the work items with `updated_at__gte` the last change.
- It needs only the API key.
- It sees only work item create and update. It does not see deletes, archives, comments, links, or other resources. A comment does not change `updated_at`.
- `previous_attributes` has the old values of the fields that changed after the start of `listen`.
- `--activities` adds the activity rows (`field`, `old_value`, `new_value`) of each change. This costs one more request for each change.
- `--since 1h` (or an RFC 3339 time) also prints the older changes.
- `-q key=value` adds a filter to the work item list.

## Webhook through a tunnel

```
plane-cli listen --tunnel --events 'workitem.*'
plane-cli listen --public-url https://example.ngrok.app --port 8080
```

- `--tunnel` starts a local server and a `cloudflared` quick tunnel (no account). Then it makes a temporary webhook in the workspace.
- The events come in real time, for all webhook resources: work items, comments, links, attachments, relations, votes, projects, cycles, modules, milestones, and pages.
- A delete has the old record in `previous_attributes`.
- It needs a workspace admin and `cloudflared` on PATH.
- The CLI checks `X-Plane-Signature`, drops a repeated `event_id`, and deletes the webhook when it stops. It also deletes the webhooks named `plane-cli listen <host> <pid>` of stopped runs on this machine.
- `--public-url URL --port N` uses your own tunnel (for example ngrok) in place of `cloudflared`.

## Common flags

- `-p ENG` keeps only the events of that project. `-W` listens to the whole workspace.
- `--events 'workitem.*,cycle.created'` selects the event names (globs). With `--tunnel`, it also sets the webhook scopes.

## The event line

Each line has the shape of a Plane v2 webhook payload, plus `source` (`poll` or `webhook`) and `key` (`ENG-42`):

```
{"source","event","entity_type","entity_id","key","event_id","data","previous_attributes","activities"}
```
