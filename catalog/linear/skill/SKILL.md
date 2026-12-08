---
name: linear-cli
description: >
  Linear CLI tool. Use when the user wants to list Linear teams, read the issues that changed last, or start work when an issue or a comment changes in Linear.
  Triggers: "linear teams", "linear issues", "watch a linear team", "when a linear issue changes".
---

# linear-cli — Linear CLI

Go CLI for Linear: teams and issues. In Trebi it also sends `issue` and `comment` events. Binary: `linear-cli`.

## Auth

The key is a Linear personal API key. In Trebi, the connection input "API key" (`LINEAR_API_KEY`) sets it, and the `--key` flag fails with "Trebi sets this value".

<!-- standalone -->

On its own, the order is: the `--key` flag, the `LINEAR_API_KEY` env, the nearest `.env` from the working folder up, then `~/.cli-tools/linear-cli/config.json` (`{"key": "lin_api_…"}`). Put `--key` before the command:

```bash
linear-cli --key lin_api_xxx teams list
```

<!-- /standalone -->

Run `linear-cli skills commands` to see all commands. Add a command path to see its flags, for example `linear-cli skills commands issues list`. Run `linear-cli --version` to see the version.

## Find a team

`teams list` lists the teams that the key can see: key, name, and id. Use the team key (for example `ENG`) with `issues list --team` and in the connection.

```bash
linear-cli teams list
linear-cli -j teams list
```

## Read the issues that changed last

`issues list` lists the issues that changed last, with the state and the time. `--team` keeps the issues of one team key. `--since` keeps the issues that changed after an RFC 3339 time. `--limit` sets the maximum number (the default is 25). Put `--json` (`-j`) before the command to get JSON.

```bash
linear-cli issues list --team ENG --since 2026-10-01T00:00:00Z
linear-cli -j issues list --team ENG --limit 10
```

In Trebi, Trebi runs `linear-cli serve` for the events. A job does not run it. `serve --sandbox` uses a fake Linear in the same process, for the checks.

## Events

- `issue`: an issue was created, changed, or removed. The room is the team key, for example `ENG`. `data` has `action`, `id`, `identifier`, `title`, `url`, `state`, and `team`.
- `comment`: a comment on an issue. The room is the team key of the issue. `data` has `action`, `id`, `body`, `url`, and `issue`.

To get events, watch a team in the connection. An empty team watches every public team. "Changes to" selects Issue, Comment, Project, or Cycle; only Issue and Comment give events now.

With Trebi Cloud, Linear sends each change at once. Only a Linear admin can let Trebi watch a team this way. Without Trebi Cloud, Trebi checks for changes every two minutes.

A switch between the live mode and the check every two minutes can send one change two times with a different event id. A job that must act one time for each change can check the issue `id` and `updatedAt`.
