---
name: microsoft-todo-cli
description: >
  Microsoft To Do CLI. Use when the user wants to read or change To Do lists, tasks, steps, links, files, or extensions, to watch a list for changes, or when a job starts from a task event of the Microsoft To Do connector.
  Triggers: "microsoft to do", "to do list", "todo tasks", "add a task to to do", "complete a to do task", "watch a to do list", "task changed in to do".
---

# microsoft-todo-cli — Microsoft To Do CLI

Go CLI for Microsoft To Do through Microsoft Graph. Binary: `microsoft-todo-cli`.

The login asks for the scopes `openid profile offline_access Tasks.ReadWrite`. The CLI cannot read mail, files, or the calendar of the account.

## Rules

- Each command takes named flags. Do not give positional arguments.
- `--list` (`-l`) takes a list id or a list name. A name is not case sensitive. When two lists have the same name, use the id.
- `--task` (`-t`) takes a task id. `--id` takes the id of a step, a link, a file, or a subscription.
- Add `--json` (`-j`) to any command for JSON output. Use JSON when you read ids or fields.
- These commands change data: each `create`, `update`, `delete`, `complete`, `reopen`, `check`, `uncheck`, `add`, and `renew`. Ask the user before you delete a list, a task, or a file.

Run `microsoft-todo-cli skills commands` to see all commands. Add a command path to see its flags, for example `microsoft-todo-cli skills commands tasks create`.

## Login

```bash
microsoft-todo-cli auth status --json   # logged_in, valid, account
```

If the login is missing or not valid, tell the user to log in again from the Trebi connection.

<!-- standalone -->

Outside Trebi, log in one time with `microsoft-todo-cli auth login`. It shows a code and a Microsoft page on stderr. Type the code on that page. The CLI keeps the login in `~/.cli-tools/microsoft-todo-cli/auth.json`. `microsoft-todo-cli auth logout` forgets the login.

The Microsoft app comes from `--client-id`, then `MICROSOFT_TODO_CLIENT_ID`, then the app of the build. The tenant comes from `--tenant`, then `MICROSOFT_TODO_TENANT`, then `common`. Put these flags before the command. In Trebi, the connection inputs set them, and the flags fail with "Trebi sets this value".

<!-- /standalone -->

## Lists

```bash
microsoft-todo-cli lists list                         # id, name, kind (defaultList, flaggedEmails)
microsoft-todo-cli lists get --list Groceries
microsoft-todo-cli lists create --name "Trip"
microsoft-todo-cli lists update --list Trip --name "Trip 2026"
microsoft-todo-cli lists delete --list "Trip 2026"     # also deletes its tasks
microsoft-todo-cli lists delta                        # all lists and a delta_link
microsoft-todo-cli lists delta --link '<delta_link>'  # only the changes since that link
```

## Tasks

```bash
microsoft-todo-cli tasks list --list Groceries                    # ID  STATUS  IMPORTANCE  DUE  TITLE
microsoft-todo-cli tasks list --list Groceries --status open      # not completed
microsoft-todo-cli tasks list --list Work --filter "importance eq 'high'" --orderby "dueDateTime/dateTime" --limit 10
microsoft-todo-cli tasks get --list Work --task <task id> --json
microsoft-todo-cli tasks create --list Work --title "Send the report" --due 2026-10-20 --importance high
microsoft-todo-cli tasks create --list Work --title "Call Ana" --reminder 2026-10-19T09:00 --tz "America/Sao_Paulo" --note "about the contract"
microsoft-todo-cli tasks update --list Work --task <task id> --title "Send the final report" --due none
microsoft-todo-cli tasks complete --list Work --task <task id>
microsoft-todo-cli tasks reopen --list Work --task <task id>
microsoft-todo-cli tasks delete --list Work --task <task id>
microsoft-todo-cli tasks delta --list Work [--link '<delta_link>']
```

Graph sorts tasks only on some fields, for example `createdDateTime` and `dueDateTime/dateTime`. `--orderby title` fails with 400. Graph keeps the dates in UTC, so `get` can show a date in UTC that you set in another time zone.

Field flags of `create` and `update`:

- `--title`, `--note` (text), `--note-html`.
- `--due` and `--start` take `YYYY-MM-DD` or `YYYY-MM-DDTHH:MM`. `none` removes the date.
- `--reminder YYYY-MM-DDTHH:MM` turns the reminder on. `--no-reminder` turns it off.
- `--tz` is the time zone of the dates. The default is `UTC`.
- `--importance` is `low`, `normal`, or `high`.
- `--status` is `notStarted`, `inProgress`, `completed`, `waitingOnOthers`, or `deferred`.
- `--category` adds one category. Repeat the flag for more. On `update`, the flags replace all categories.
- `--recurrence` takes a Graph `patternedRecurrence` as JSON. `none` removes it. Example: `'{"pattern":{"type":"weekly","interval":1,"daysOfWeek":["monday"]},"range":{"type":"noEnd","startDate":"2026-10-12"}}'`.
- `--data` takes more `todoTask` fields as JSON, or `@file`. A named flag wins over the same field in `--data`.

## Steps (checklist items)

```bash
microsoft-todo-cli checklist create --list Trip --task <task id> --name "Passport"
microsoft-todo-cli checklist check  --list Trip --task <task id> --id <step id>
```

For all step commands, and for the links, files, and extensions of a task, read [steps, links, files, and extensions](references/items.md).

<!-- standalone -->

To watch lists for changes outside Trebi, or to manage Graph subscriptions yourself, read [watch](references/watch.md).

<!-- /standalone -->

## In a Trebi run

The connector sends one event type, `task`, for each task created, changed, or deleted in a watched list. The room is the list. For the data and the watch modes, read [Trebi events](references/trebi.md).
