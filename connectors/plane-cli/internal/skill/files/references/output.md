---
description: The shape of a command, the body and query flags, table and JSON output, pages, bulk and upsert commands, and views.
---

# Flags and output

## The shape of a command

```
plane-cli <noun> [<sub-noun>] <verb> [positional ids] [flags]
```

- The positional arguments are the path ids other than the workspace and the project, in path order. Example: `plane-cli wi comment get ENG-12 <comment-id>`.
- Each body and query parameter has a typed flag in kebab-case (`--target-date`, `--label-ids`). An array flag is repeatable or comma-separated.
- Run `plane-cli skills commands <path>` or `<command> --help` to see the flags. `--help` also shows the API path and the docs link.

## Generic flags

Each API command also has these flags:

- `--data/-d '<json>'` (or `@file`, `-` for stdin) sets the base body. The typed flags go on top of it.
- `--set key=value` sets any body field. The CLI finds the value type (number, bool, JSON).
- `--null key` sends `null`.
- `--filter/-q key=value` sets any query parameter, for example `-q state_group__in=started,completed`.
- `--all/-a` and `--max N` follow all pages of a GET list: the cursor first, then the offset.
- `--dry-run` prints the request. It does not send it.

```
plane-cli wi update ENG-42 --set estimate_point=null --dry-run
plane-cli -p ENG wi list -q state_group__in=started,completed -q expand=state,assignees
plane-cli -p ENG wi create -d @item.json --priority urgent
```

## The workspace and the project variant

Some commands have a workspace variant and a project variant (for example `page`, `view`, `template`, `work-item-type`, and `wi list`). With a project set, the project variant is the default. `-W` (`--workspace-scope`) forces the workspace variant.

```
plane-cli page list -W
plane-cli -p ENG view list
```

## Output

- The default output is a table. `-c` selects the columns, with dotted paths (`-c sequence_id,name,state.name`). Add `-q expand=state` so that `state.name` has a value.
- `-j` (or `-o json`) prints the API response, with the list envelope. With `--all`, the output is a JSON array.
- A list shows one page and a page footer on stderr. Use `--all` for all items, or `-q per_page=200`.
- In the v2 lists, `per_page` is 50 by default and 200 at most. The offset is 10000 at most. Use `--all` for large sets.

## Bulk and upsert commands

- A bulk command takes `--data '{"items":[...]}'` or `--data '{"ids":[...]}'`, with 50 items at most. Add `"all_or_none": true` as necessary.
- The table shows `index`, `result`, `id`, `code`, and `detail` for each item, then `succeeded: N  failed: N`.
- A failed item does not give a non-zero exit code. Read `failed`.
- An upsert command prints `upsert: created` or `upsert: updated` on stderr.

```
plane-cli -p ENG wi bulk-create --items @items.json
plane-cli -p ENG wi bulk-delete -d '{"ids":["<uuid>","<uuid>"]}'
plane-cli -p ENG state upsert --name Review --color '#3f76ff' --group started --external-id review --external-source sync
```

## JSON body fields

Some body fields are JSON objects, but the API docs call them "string": `filters`, `display_filters`, `display_properties`, `logo_props`, `view_props`, `config`, `settings`, and `metadata`. The CLI sends the value as JSON when it starts with `{` or `[`, or when it is `@file` or `-`. Bad JSON gives an error, and the CLI sends nothing.

`--filters` (a view body field) is not `--filter/-q` (a query parameter).

## Views

```
plane-cli -p ENG view create --name "Urgent" --filters '{"priority":["urgent"]}' --display-filters '{"layout":"list","group_by":"state"}'
plane-cli view create --name "All urgent" --filters '{"priority":["urgent"]}'   # workspace view (no project set, or -W)
```

- The view columns are `display_properties` (a map of column to bool). The child items are `display_filters.sub_issue`.
- A PATCH replaces the whole object, so send all keys. Get the object, change it, and send it back:

```
plane-cli -W view get <id> -j -q fields=display_properties > props.json
plane-cli -W view update <id> --display-properties @props.json
```
