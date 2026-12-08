---
description: The task event of the Microsoft To Do connection, its data, and how the connection watches a list.
---

# Trebi events

Trebi starts the connector (`microsoft-todo-cli serve`). Do not start it yourself. Watch a list in the connection to get its events.

## The task event

The connector sends one event type, `task`. The room is the list. The data has:

- `change`: `created`, `updated`, or `deleted`.
- `task_id` and `list_id`.
- `title`, `status`, `importance`, `categories`, `note`, `due`, `start`, `reminder`, `has_attachments`, `created_at`, `completed_at`, and `modified_at`. A deleted task has only `change`, `task_id`, and `list_id`.

Microsoft does not tell who changed a task, so the event has no sender. To read the steps, links, or files of the task, use the commands of [steps, links, files, and extensions](items.md) with `--list <list_id> --task <task_id>`.

## How the connector watches a list

- With a Trebi Cloud link, Microsoft sends each change at once (live). The connector renews the link before it expires.
- Without a link, the connector asks Microsoft for the changes every 5 minutes (poll).
- A switch between live and poll can repeat one change with another event id. A job that starts from a task event must accept the same change two times. Use `task_id` and `modified_at` to find a repeat.
