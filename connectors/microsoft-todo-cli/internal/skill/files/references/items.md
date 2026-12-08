---
description: The steps (checklist items), links, files, and extensions of a task, with their commands.
---

# Steps, links, files, and extensions

## Steps (checklist items)

```bash
microsoft-todo-cli checklist list   --list Trip --task <task id>
microsoft-todo-cli checklist create --list Trip --task <task id> --name "Passport"
microsoft-todo-cli checklist check  --list Trip --task <task id> --id <step id>
microsoft-todo-cli checklist uncheck --list Trip --task <task id> --id <step id>
microsoft-todo-cli checklist update --list Trip --task <task id> --id <step id> --name "Passport and visa"
microsoft-todo-cli checklist delete --list Trip --task <task id> --id <step id>
```

## Links (linked resources)

A link points from a task to an item in another app.

```bash
microsoft-todo-cli links list   --list Work --task <task id>
microsoft-todo-cli links create --list Work --task <task id> --app "GitHub" --name "Issue 42" --url "https://github.com/o/r/issues/42" [--external-id 42]
microsoft-todo-cli links update --list Work --task <task id> --id <link id> --name "Issue 42 (closed)"
microsoft-todo-cli links delete --list Work --task <task id> --id <link id>
```

## Files (attachments)

A file can have at most 25 MB. The CLI sends a file of 3 MB or more in parts.

```bash
microsoft-todo-cli attachments list --list Work --task <task id>                 # ID  NAME  TYPE  SIZE
microsoft-todo-cli attachments add  --list Work --task <task id> --file ./report.pdf [--name "Report.pdf"]
microsoft-todo-cli attachments get  --list Work --task <task id> --id <file id> -o ./report.pdf   # -o - writes to stdout
microsoft-todo-cli attachments delete --list Work --task <task id> --id <file id>
```

## Extensions (custom data)

An open extension keeps your own JSON fields on a list, or on a task with `--task`. For some accounts, for example personal Microsoft accounts, Microsoft does not list extensions: `extensions list` fails with 404. Then use `extensions get --name`.

```bash
microsoft-todo-cli extensions create --list Work [--task <task id>] --name com.example.sync --data '{"externalId":"A-1"}'
microsoft-todo-cli extensions get    --list Work [--task <task id>] --name com.example.sync
microsoft-todo-cli extensions update --list Work [--task <task id>] --name com.example.sync --data '{"externalId":"A-2"}'
microsoft-todo-cli extensions list   --list Work [--task <task id>]
microsoft-todo-cli extensions delete --list Work [--task <task id>] --name com.example.sync
```
