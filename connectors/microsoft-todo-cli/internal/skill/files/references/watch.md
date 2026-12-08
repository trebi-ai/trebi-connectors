---
description: Watch lists for task changes from the CLI, and manage Graph subscriptions (webhooks) yourself.
standalone: true
---

# Watch lists and Graph subscriptions

In Trebi, do not use these commands. The connection sends the task events. Read [Trebi events](trebi.md).

## Watch changes

`watch` asks Microsoft for the changes of the lists, at each interval. It writes one JSON line for each change, until it stops. It needs no public URL.

```bash
microsoft-todo-cli watch --list Work --list Groceries --interval 30s [--from-start]
# {"change":"created","list":"Work","list_id":"...","task":{...},"at":"2026-10-09T12:00:00Z"}
```

`change` is `created`, `updated`, or `deleted`. A deleted task has only its `id` and `@removed`. When a task is created and deleted between two polls, Microsoft can send no change for it.

## Graph subscriptions (webhooks)

A subscription makes Microsoft post each task change of a list to a public HTTPS URL. The URL must send back the `validationToken` query value as `text/plain` with status 200 in 10 seconds. A subscription ends after at most 70h30m. Renew it before then.

```bash
microsoft-todo-cli subscriptions create --list Work --url https://example.com/hook [--change-type created,updated,deleted] [--expires 70h] [--client-state <secret>]
microsoft-todo-cli subscriptions list
microsoft-todo-cli subscriptions get   --id <subscription id>
microsoft-todo-cli subscriptions renew --id <subscription id> [--expires 70h]
microsoft-todo-cli subscriptions delete --id <subscription id>
```

The Trebi connector makes and renews its own subscriptions. Do not delete a subscription that you did not make.
