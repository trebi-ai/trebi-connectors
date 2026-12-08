---
description: The commands and flags of each noun - account, user, organization, conversation, note, task, project, meeting, nps, custom-object, survey, and admin.
---

# Resources

Each noun is a command group: `vitally-cli <noun> <command>`. `bulk *` is `bulk {delete|create|update}`. See [Bulk](bulk.md).

## account (alias: accounts)

- `list [--status active|churned|activeOrChurned] [--organization-id ID] [--all]`. Columns: ID, External ID, Name, MRR, Updated.
- `get <id>`: the full account (key and value).
- `create --external-id X --name N [--organization-id ID --trait k=v]`.
- `update <id> [--name --organization-id|--organization-id-null --trait]`.
- `delete <id>`: permanent.
- `health-scores <id>`: the health-score breakdown.
- `users <id>`: the users of the account.
- `list-related {notes|tasks|conversations|projects|meetings|nps} <account-id>`.
- `bulk {delete|create|update}`.

## user (alias: users)

- `list [--account-id ID --organization-id ID --all]`.
- `get <id>`; `search (--external-id|--email|--email-subdomain)`.
- `create --external-id X (--account-ids ID… | --organization-ids ID…) [--name --email --avatar --join-date --trait]`.
- `update <id> [...]`; `delete <id> [--delete-on TS]`; `bulk {delete|create|update}`.
- A user delete is scheduled, not immediate. See "Conventions" in the guide.

## organization (aliases: org, orgs)

- `list [--all]`, `get <id>`, `create --external-id X --name N [--trait]`, `update <id>`, `delete <id>` (permanent), `bulk *`.

## conversation (alias: conv)

- `list [--account-id --organization-id --all]`, `get <id>`, `create --subject S [--external-id --messages-json '[…]' --trait]`, `update <id>`, `delete <id>`, `bulk *`.

## note (alias: notes)

- `list [--archived --source --account-id --organization-id --all]`, `get <id> [--source]`.
- `create (--account-id|--organization-id) --note HTML --note-date TS [--subject --author-id --category-id --tag --external-id --trait]`.
- `update <id> [--source --account-id --organization-id ...]`, `delete <id>`, `categories`, `bulk *`.
- To move a note to another account, run `note update <id> --account-id <dest>`. You can change `accountId` with a PUT.

## task (alias: tasks)

- `list [--archived --source --account-id --organization-id --all]`, `get <id> [--source]`.
- `create --name N (--account-id|--organization-id) [--description --due-date --completed-at --assigned-to-id --category-id --tag --trait]`.
- `update <id> [--source --account-id --organization-id ...]`, `delete <id>` (archives), `categories`, `bulk *`.
- To move a task to another account, run `task update <id> --account-id <dest>`. You can change `accountId` with a PUT.

## project (alias: projects)

- `list [--archived --account-id --organization-id --all]`, `get <id>`.
- `create --template-id T (--account-id|--organization-id) [--name --target-start-date --target-completion-date --project-status-id --project-category-id --owned-by-vitally-user-id --trait]`.
- `update <id>`, `delete <id>`.
- `move <current-account-id> <project-id> (--to-account-id|--to-organization-id) [--reparent-tasks]`. You cannot move a project with a PUT. It uses a special move endpoint. `--reparent-tasks` (default true) also moves the tasks that link to the project. It does not move the account tasks that have no project.
- `link-task <project-id> <task-id> [--milestone --source]`, `unlink-task <project-id> <task-id> [--source]`.
- `templates [--category-id]`, `categories`, `bulk *`.

## meeting (alias: meetings)

- `list [--archived --account-id --organization-id --all]`, `get <id>`.
- `create --title T --external-id X --participants-json '[…]' [--description --location --start --end --recording-url --summary --source --trait]`.
- `update <id>`, `delete <id>`.
- `participant add <meeting-id> --json '{…}'`, `participant remove <meeting-id> <participant-id>`.
- `transcript get <meeting-id>`, `transcript set <meeting-id> --json-file F`, `transcripts` (list), `bulk *`.
- A meeting has no `accountId`. Its account link comes from the participants, but only the calendar sync makes this link. A meeting that `create` makes stays at `accounts: []`, also when the participants are users of the same account. Vitally also does not support meeting updates over REST. Thus you can only export meetings: read and archive them, but do not migrate them.

## nps

- `list [--target accounts|organizations --account-id --organization-id --all]`, `get <id>`.
- `create --user-id U --score 0-10 --responded-at TS [--feedback --external-id]`, `update <id>`, `delete <id>`, `bulk *`.

## custom-object (aliases: custom-objects, co)

- `list`, `get <id>`, `create --name N --label L --write-mode W [--custom-fields-json]`, `update <id>`.
- `instances list <custom-object-id> [--archived --all]`.
- `instances bulk delete <custom-object-id> [instance-id…]`: **the main target of a bulk delete**.
- `instance search <custom-object-id> (--id|--external-id|--customer-id|--organization-id|--custom-field-id+--custom-field-value)`.
- `instance create <custom-object-id> --name N [--external-id --customer-id --organization-id --description --owned-by-vitally-user-id --trait]`.
- `instance update <custom-object-id> <instance-id> [...]`; `instance delete <custom-object-id> <instance-id>`.
- `instance link {account|organization|unlink-account|unlink-organization} <custom-object-id> <instance-id> <key> [--source]`.

## survey (alias: surveys), read-only

- `responses <survey-id>`, `response <response-id>`, `question <question-id>`.

## admin (alias: admins), read-only

- `search --email E`. Columns: ID, Name, Email, License.
