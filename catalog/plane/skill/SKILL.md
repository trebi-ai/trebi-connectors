---
name: plane-cli
description: >
  Go CLI for the Plane (plane.so) project-management REST API, Cloud or
  self-hosted. Covers the full API surface: projects, work items (issues) and
  their comments, links, attachments, worklogs, activity, relations, and
  property values; states, labels, cycles, modules, milestones, epics,
  initiatives, intake, pages, views, templates, work item types and custom
  properties, workflows, estimates, customers, releases, teamspaces, members,
  invitations, webhooks, automations, stickies, and assets. Uses the v2 API
  where it exists and the v1 API for v1-only resources. Authenticates with a
  personal access token in the X-Api-Key header. Triggers: "plane", "plane.so",
  "plane work item", "plane issue", "create plane issue", "plane project",
  "plane cycle", "plane module", "plane epic", "plane page", "plane comment",
  "plane state", "plane label", "plane-cli". `plane-cli serve` is the Trebi
  connector (trebi-connector/1); `plane-op search|get|list` runs its read-only
  operations.
---

# plane-cli: work in Plane

`plane-cli` reads and changes the data of Plane (plane.so), on Plane Cloud or on a Plane server of your own. Each call of the Plane API has a command:

```
plane-cli <noun> [<sub-noun>] <verb> [ids] [flags]
```

The output is a table. Add `-j` to get JSON. Run `plane-cli skills commands` to see all commands. Add a command path to see its flags, for example `plane-cli skills commands work-item create`.

## Auth and defaults

When Trebi or another app (for example OverSire) runs `plane-cli`, that app sets the key and the Plane address. Do not log in. In Trebi, the default workspace is the first workspace of the connection.

<!-- standalone -->

Outside Trebi, log in one time with `plane-cli auth login`. A key works only in the workspace that made it. To log in, to add a key for a second workspace, and to change the saved settings, read [setup](references/setup.md).

<!-- /standalone -->

- `plane-cli auth status` makes sure that the key works.
- `plane-cli auth show` prints the settings in use. The key is masked.

| Flag | Meaning |
|---|---|
| `--workspace/-w` | Workspace slug (from the Plane URL) |
| `--project/-p` | Project UUID or identifier (for example `ENG`) |
| `--workspace-scope/-W` | Use the workspace variant of a command that has a workspace and a project variant |
| `--json/-j`, `--output/-o` | JSON, or `table` |
| `--columns/-c` | Table columns, comma-separated. Dotted paths are allowed (`state.name`). |
| `--verbose/-V` | Print the HTTP details to stderr |

Put a global flag before or after the command. There is no API to list the workspaces. Get the slug from the Plane URL.

## Identifiers

- A project is a UUID or its identifier (`ENG`).
- A work item is a UUID or its key (`ENG-123`). A key also sets the project, so `-p` is not necessary.
- The CLI finds the UUIDs for you. This includes the v1 commands, which need UUIDs in the API.
- Work item id lists (`--add`, `--remove`, `--issues`, `--work-items`, `--work-item-ids`) also accept keys such as `ENG-123`.
- `wi create` and `wi update` accept names: `--state "In Progress"`, `--labels bug,auth`, `--assignees ana@example.com`, `--type Bug`, `--parent ENG-118`, `--estimate 5`.

## Find projects, states, and labels

```
plane-cli project list -c id,identifier,name
plane-cli -p ENG state list -c id,name,group
plane-cli -p ENG label list -c id,name
```

## Find work items

```
plane-cli -p ENG wi list --all -c sequence_id,name,state.name,priority -q expand=state
plane-cli -p ENG wi list --state-group started -j
plane-cli -p ENG wi search --search "login bug"
plane-cli wi get ENG-42 -j
```

`wi list` shows one page (50 items) and a page footer on stderr. Add `--all` to get all pages.

## Create and change work items

```
plane-cli -p ENG wi create --name "Login fails" --priority high --state Todo --labels bug
plane-cli -p ENG wi create --name "Spec" --description-md @spec.md
plane-cli wi update ENG-42 --state Done
plane-cli wi update ENG-42 --state "In Progress" --assignees ana@example.com
```

- Plane keeps rich text as HTML. Use `--description-md` with Markdown text, `@file`, or `-` for stdin. The CLI changes it to HTML.
- `wi update` refuses a closed state (group `completed` or `cancelled`) when the work item has open sub-items. It exits with code 1 and sends nothing: `ENG-1 has 2 open sub-items: ENG-2, ENG-5. Close them first, or add --force`. Close the sub-items first. Use `--force` only when the user tells you to keep them open.

For Markdown, links, relations, pages, uploads, downloads, and intake, read [work items](references/work-items.md).

## Comments

```
plane-cli wi comment list ENG-42 -j
plane-cli wi comment create ENG-42 --comment-md 'Fixed in #123. **Deployed** to staging.'
plane-cli wi comment create ENG-42 --comment-md @note.md
```

## Cycles

```
plane-cli -p ENG cycle list -c id,name,start_date,end_date
plane-cli -p ENG cycle manage-work-items <cycle-id> --add ENG-42,ENG-43
```

`--remove` takes work items out of the cycle. `module manage-work-items` and `milestone manage-work-items` work the same.

## Other calls

- Body flags, query flags, JSON output, pages, bulk commands, and views: read [flags and output](references/output.md).
- A call that has no command: read [raw requests](references/api.md).

<!-- standalone -->

To watch Plane for changes outside Trebi, read [listen](references/listen.md).

<!-- /standalone -->

## In a Trebi run

The connection gives events and three read-only operations: `search`, `get`, and `list`. Each operation runs as `plane-op <name>` with JSON on stdin. Read [Trebi events and operations](references/trebi.md).

## Notes for agents

- Run `plane-cli skills commands <path>` or `<command> --help` before you use a command. The output shows the exact flags and the required fields.
- Use `--dry-run` to see a write request before you send it.
- Use `-j` when you parse the output. The JSON is the API response, with the list envelope. With `--all`, it is a JSON array.
- The CLI prints the API errors (`code`, `detail`, `errors`). On 429, it waits for `Retry-After` and tries again.
- `--filters` (a view body field) is not `--filter/-q` (a query parameter).
- Some features must be on in the project first, for example epics: `plane-cli -p ENG project features update --is-epic-enabled`. Worklogs and intake also need a project setting. If not, the API gives 404.
