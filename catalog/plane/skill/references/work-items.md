---
description: Write descriptions and comments in Markdown, and add links, relations, pages, worklogs, files, and intake items.
---

# Work items in depth

## Markdown

Plane keeps rich text as HTML. It does not read Markdown. Each HTML body field has a Markdown flag: `--description-md` (for `--description-html`) and `--comment-md` (for `--comment-html`). The value is Markdown text, `@file`, or `-` for stdin.

```
plane-cli -p ENG wi create --name "Spec" --description-md @spec.md
plane-cli wi update ENG-42 --description-md @spec.md
cat notes.md | plane-cli wi comment create ENG-42 --comment-md -
```

- The CLI changes GitHub Flavored Markdown to HTML: headings, emphasis, `~~strike~~`, autolinks, tables, fenced code with a language, block quotes, and lists.
- A bullet list in which each item is a task (`- [ ]` or `- [x]`) becomes a Plane checklist (`data-type="taskList"`). A list with other items, or a numbered list, keeps a plain checkbox.
- Raw HTML in the Markdown goes through as it is.
- The CLI refuses bad input with an error and sends no request: empty input, input that is not UTF-8, NUL bytes, and a code fence that is not closed (`markdown: line 12: code fence "```" is not closed`).
- Do not use the `-md` flag and the `-html` flag together.
- Use `@file` or `-` for long text. This keeps the shell quotes simple.

## Sub-items and parents

```
plane-cli -p ENG wi create --name "Write the tests" --parent ENG-118
plane-cli -p ENG wi list --parent-id <uuid> -c sequence_id,name,state.name -q expand=state
```

`wi update` refuses a closed state when the work item has open sub-items at any level. `--dry-run` prints the result of this check on stderr.

## Links, relations, and pages

```
plane-cli wi link create ENG-42 --url https://example.com/pr/123 --title "Fix"
plane-cli wi link list ENG-42
plane-cli wi relation create ENG-42 --relation-type blocking --issues ENG-43
plane-cli wi relation list ENG-42
plane-cli wi page add ENG-42 --page-id <page-id>
```

`--relation-type` is one of `blocking`, `blocked_by`, `duplicate`, `relates_to`, `start_before`, `start_after`, `finish_before`, and `finish_after`.

## Activity and worklogs

```
plane-cli wi activity list ENG-42
plane-cli wi worklog create ENG-42 --duration 90 --description "Review"
plane-cli -p ENG wi worklog summary
```

`--duration` is in minutes. The project must have worklogs on.

## Upload a file

`upload` does three steps: it makes the record, it sends the file to the storage URL, and then it confirms the record.

```
plane-cli wi attachment upload ENG-12 ./screenshot.png
plane-cli asset upload ./logo.png
plane-cli user asset upload ./avatar.png --entity-type USER_AVATAR
```

## Download a file

`wi attachment download` and `asset download` save the files with their own names. With no ids, `wi attachment download` saves all uploaded attachments of the work item. `asset download` needs ids, because the asset list holds each attachment of the workspace.

```
plane-cli wi attachment download ENG-12                  # all attachments, into .
plane-cli wi attachment download ENG-12 <id> -d ./files  # one attachment, into ./files
plane-cli wi attachment download ENG-12 <id> -O out.png  # set the file path
plane-cli wi attachment download ENG-12 <id> -O - | jq . # write to stdout
plane-cli asset download <id> [<id>...] -d ./files       # workspace assets (ids from asset list)
```

- `-d/--dir` sets the folder (default `.`). `-O/--out` sets the path of one file; `-` is stdout. `-f/--force` writes over a file that exists.
- With `-j`, the command prints `[{id,name,size,path}]`.
- The v2 API gives only metadata, so the commands use the v1 detail endpoint. It gives a presigned storage URL. The commands do not send the API key to the storage.

## Intake

```
plane-cli -p ENG intake create --name "Bug report" --source-email user@example.com
plane-cli -p ENG intake list
plane-cli -p ENG intake update <intake-id> --status 1     # accept
```

- The project needs intake on: `plane-cli project update ENG --set intake_view=true`.
- The `status` values are: -2 pending, -1 declined, 0 snoozed, 1 accepted, 2 duplicate.
- `intake create` also makes a linked work item (`work_item_id`).

## Epics

Epics need a Plane plan that has them, and the project feature: `plane-cli -p ENG project features update --is-epic-enabled`. If not, the API gives 404 "Epic is not enabled".

```
plane-cli -p ENG epic list
plane-cli -p ENG epic add-work-items <epic-id> --work-item-ids ENG-42,ENG-43
```
