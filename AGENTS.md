# AGENTS.md

Instructions for humans and coding agents who work in `trebi-connectors`.

## What this repository is

`trebi-connectors` holds the connectors of [Trebi](https://github.com/trebi-ai/trebi) that live outside the daemon. It is public. It has four parts:

- The public catalog. Trebi writes and reviews every entry. CI signs and publishes it to `catalog.trebi.ai`.
- The public template catalog: agent templates in `templates/`. Trebi reviews each entry. CI builds one bundle for each version, signs a separate template index, and publishes both to the same bucket. The connector index does not change. A later ticket can rename the repository to `trebi-catalog`.
- The Go SDK for the `trebi-connector/1` protocol.
- The source of the programs that the catalog builds: `whatsapp-cli`, `discord-cli`, `github-cli`, `linear-cli`, `notion-cli`, `microsoft-todo-cli`, `mailbox`, `web-cli`, `host-cli`, `axiom-cli`, `slack-cli`, `vnc-cli`, `plane-cli`, `bitwarden-cli`, `infisical-cli`, and `browser-cli`.

The daemon owns the protocol, the manifest schema, and the conformance checks. This repository implements them. `README.md` has the publish flow and the SDK release steps.

## Layout

| Folder | What it is |
|---|---|
| `catalog/<name>/` | One entry: `trebi-connector.yaml`, `skill/SKILL.md` and optional `skill/references/*.md`, and event schemas in `schemas/`. |
| `catalog/schemas/` | The shared event schemas, for example `mail.received.json`. It is not an entry. Each entry that sends one of these types keeps a byte-identical copy in its `schemas/` folder; `scripts/validate.sh` checks it. |
| `schema/` | The manifest JSON Schema, vendored byte-identical from `trebi/internal/connectors/manifest/schema.json`. Do not edit it here. |
| `templates/<name>/` | One template entry: `trebi-template.yaml` (`version`, `publisher`, `featured`), `TEMPLATE.md`, optional `MEMORY.md`, `jobs/<job>/JOB.md` with its report folder, and `skills/<skill>/**`. The official Trebi templates are here. |
| `schema/trebi-template.schema.json` | The schema of `manifest.json` in a template bundle, vendored byte-identical from `trebi/internal/templates/trebi-template.schema.json`. Do not edit it here. |
| `tools/catalogctl/testdata/contract/` | The bundle fixtures, vendored byte-identical from `trebi/internal/templates/testdata/contract/`. Do not edit it here. `catalogctl` tests its manifest and its bundle against them. |
| `sdk/` | The Go SDK (module `github.com/trebi-ai/trebi-connectors/sdk`). `sdk/contract/` is vendored from `trebi/internal/connectors/protocol/testdata/contract/`. Do not edit it here. |
| `connectors/<cli>/` | The source of one program: a normal CLI plus a `serve` command that speaks the protocol. `scripts/build.sh [version] [output]` builds it. |
| `tools/catalogctl/` | Validates the entries and the template entries, lists the pending builds, and writes and signs `index.json` and the template index. |
| `scripts/` | `validate.sh` checks the catalog. `validate.sh --conformance` runs `trebi connector conformance` on each entry. `validate.sh --lint --template <name>` runs `trebi template lint` on each template bundle and folder. `publish.sh` uploads to R2. |
| `.claude/skills/connector-authoring/` | The skill with the full steps to build a connector program. |

Each `go.mod` and `go.work` pin Go with the line `toolchain go1.26.5`. In workspace mode, Go reads the line in `go.work`. `mise.toml` sets `GOTOOLCHAIN` to the same version, so a shell with mise always runs that Go and downloads it when it is missing. Run `mise trust` once in each new clone or worktree. Without mise, an older local Go downloads and runs the pin, but a newer local Go wins over the line. CI reads the same line (`actions/setup-go@v6`, with `go-version-file` set to `go.mod` or `go.work`). To change the version, change all `toolchain` lines and `mise.toml` together.

## Rules for a catalog entry

- The folder name is the `name` field of the manifest.
- `skill/` is the only copy that you edit. A program keeps a byte-identical copy of the whole folder in `connectors/<cli>/internal/skill/files/`. `go generate ./internal/skill` makes it, and `scripts/validate.sh` fails when it is missing or differs.
- Bump `version` for each change to the entry or to its program. A refactor of a program that changes no behavior needs no bump. It ships with the next version. A published version is immutable.
- A required input has a `label`. The label is the name that the user sees, not an env var name.
- Run `scripts/validate.sh` before a PR. For an entry with a program, also run `scripts/validate.sh --conformance <name>`.
- Write all prose in ASD-STE100 Simplified Technical English. Write one paragraph per line, with no hard wraps.

## Rules for a template entry

- The folder name is the template name. It matches `^[a-z0-9][a-z0-9-]{0,63}$`. The names `catalog`, `sources`, `import`, and `check-updates` are reserved.
- Bump `version` in `trebi-template.yaml` for each change. A published version is immutable: CI refuses other content for a published version.
- Each tag in `TEMPLATE.md` is in the list `home`, `work`, `developer`, `marketing`. `featured` in `trebi-template.yaml` is a flag, not a tag.
- Each connector that the template names is in `catalog/`. `email` is built in and always allowed.
- `id` in `TEMPLATE.md` is only for the publisher `trebi`, and then it is required. It keeps the fixed id of an official template. Do not use the `from` key.
- Official templates (publisher `trebi`) are built into Trebi. They change in a user build only with a Trebi release. After a change, `scripts/vendor-templates.sh` in `trebi` copies the published files.
- Run `scripts/validate.sh --lint --template <name>` before a PR. It needs a `trebi` on `PATH` with `template lint`.
- Do not edit the vendored schema or the contract fixtures here. Change them in `trebi` first.

## Connectors outside the catalog

An author who does not publish to the catalog can share a connector as a GitHub link. Trebi does not review it. Put `trebi-connector.yaml` in the folder of the tool, and set `install.build: {go: <package>}`. The package path is relative to the folder, and the folder (or a parent in the download) needs a `go.mod`. The daemon builds the program with `go build` on the computer of the user. The user adds the connector with `trebi connector add <link>` or with "From a link" in the UI. Run `trebi connector check-link <link>` until every row passes. `install.build` is for a link only: a catalog entry uses `install.catalog`. The guide `trebi guide connectors-and-rules`, section "Make a folder a connector", has the full manifest example.

## Adapter folder contract

These rules are for every connector program. `docs/trebi/backend-0808.md` §3.14 points here. This list is the owner of the contract. `.claude/skills/connector-authoring/SKILL.md` has the full steps and the checklist before a PR.

1. **Durable data goes in `TREBI_STATE_DIR`.** This is the message store, the dedupe files, and downloaded attachments that the user can refer to later. A program without `login.home` also keeps the login session there. A program that lists `login.home` keeps the login of this machine in its standalone login folder, and keeps a separate login in `TREBI_LOGIN_DIR`. A program whose login store allows one writer only (for example a single SQLite session) does not list `login.home`. The program writes no durable data to another place when `TREBI_STATE_DIR` is set.
2. **Data that can be built again goes in `TREBI_CACHE_DIR`.** This is temp files, thumbnails, and indexes that the program can make from the state. The daemon can delete this folder when the process is stopped.
3. **Logs go to stderr.** The daemon writes them to `logs/stream.jsonl`, shows them in the UI, and applies rotation. The program writes no log files. Stdout is for the protocol only. In Trebi mode a log line has no time stamp: the daemon adds the time to each line, and Trebi shows it as `YYYY-MM-DD HH:mm:ss` in the local time of the user. Outside Trebi, a line starts with the local time as `YYYY-MM-DD HH:mm:ss`. `sdk.SetDefaultLogger` does both; call it first in `main`. The conformance check warns on a line that starts with a time stamp, and the catalog check fails on it.
4. **Paths in state are relative.** A file in the state folder never holds an absolute path. A restore can put the folder under a different home. A path in an event (for example an attachment `path`) can be absolute, because the daemon uses it at once.
5. **Empty state is normal.** A new connection and a restore without state start with an empty folder. The program then sends `status` `auth_required` (or `connecting` when it needs no login). It does not fail.
6. **Old state is normal.** A restore can give state from an older version of the program. The program upgrades its own state format at start. State from a newer version gives `status` `error` with a clear message. It does not delete data.
7. **One writer.** The daemon runs one `serve` process for each connection. `serve` holds a lock in the state folder. A CLI command of the same program that runs in a job forwards to `serve` through a socket in the state folder, or opens the state read-only. Socket names are short: the full path stays under 104 bytes. The connection folder path is at most 78 bytes on a normal home, so `state/` plus a name of up to 16 bytes is safe.
8. **Clean stop.** On `shutdown`, the program flushes and closes its files (for SQLite: a WAL checkpoint and close). A backup stops the connection, copies the folder, and starts it again, so the copy is always consistent.
9. **Trebi mode (D14).** When `TREBI_STATE_DIR` is set, a program reads no config file of its home. A program that lists `login.home` reads only its login from its home; it takes each setting from the env. No `.env` search, no second env name, no fallback store. A missing setting gives `status` `auth_required` that names the input.
10. **Standalone first.** A connector program is a normal tool that works with no Trebi. When `TREBI_STATE_DIR` is not set, it uses its own defaults, flags, env names, and config files (for example `~/.whatsapp-cli` or `~/.cli-tools/discord-cli/config.json`). Trebi adds a mode; it removes nothing from the standalone tool. Write the choice between the two modes in one place, the config package of the program, so that no other code reads the home folder.
    - **Precedence.** When `TREBI_STATE_DIR` is set, the Trebi values win over everything: over the standalone env names, the config files, the `.env` files, and the flags that select a store or a credential.
    - **Flags in Trebi mode.** A flag that selects a store or a credential (`--store`, `--token`) fails in Trebi mode with the message "Trebi sets this value". It does not quietly win, and it is not quietly ignored. So an agent in a run cannot point the program at the personal store of the user.
    - **A login of this machine.** A program that lists `login.home` keeps the login of this machine in its standalone login folder, and keeps a separate login in the folder of `TREBI_LOGIN_DIR`. In Trebi mode it reads no config file of its home; it reads only its login from its home, and it takes each setting from the env. A program whose login store allows one writer only (for example a single SQLite session) does not list `login.home`. `bitwarden-cli` and `infisical-cli` wrap a program that keeps its own login on this machine (`rbw`, `infisical`). They use the default login of the wrapped program, because the user logs in to it, not to Trebi. They never read a config file of the wrapped program. In Trebi mode they remove the variables that select another login (`RBW_PROFILE`, and each `INFISICAL_*` variable except `INFISICAL_DOMAIN`, which is a connection input), and `--profile` and `--domain` fail with "Trebi sets this value".
11. **Commands that write settings.** A command that stores a setting outside Trebi (for example `discord-cli auth set`) fails in Trebi mode with the message "Set this value in Trebi". The value must come from the connection inputs, not from a file that the program writes. A secret source also refuses its `set`, `update`, and `delete` commands in Trebi mode: Trebi writes a secret value only through the approved `secrets/set`, `secrets/update`, and `secrets/delete` calls.
12. **The `skills` command.** Each program prints its own skill with `<bin> skills`. The package `sdk/skills` does the work; `sdk/README.md` ("Skills") has the API. `sdk/skills/cliv2` and `sdk/skills/cliv3` convert the command tree of urfave/cli.
    - **Standard forms.** `<bin> skills [--raw]` prints the index: each skill, one line, with a pointer to `<bin> skills commands`. `<bin> skills <name> [--raw]` prints the guide. `<bin> skills <name>/<FILE>` prints one sub-file. `<bin> skills <topic> [--raw]` prints one topic; it stays as the short alias for `<name>/references/<topic>.md`. An unknown topic gives a non-zero exit and the list of topics. `<bin> skills commands [path...]` prints one level of the command tree, with a short summary of the next level; at a leaf, it prints all flags and the inherited flags. `<bin> skills --json` prints `{bin, name, version, topics, commands}` with the full tree and the effective marks of each node. `<bin> skills --setup <dir>` writes the pointer skill to `<dir>/<name>/SKILL.md`. It is the primary form, and toolbed and other ledgers use it. `<bin> skills --export <dir>` writes the full skill text to `<dir>/<name>/`. `--raw` prints the file with its frontmatter and markers.
    - **One edited copy.** The catalog `skill/` folder is the only copy that you edit. The pointer that `--setup` writes must agree with that folder: the same name, the same description, and a command for each topic that works. `--export` writes the full text of the folder, and `catalogctl` checks that it equals the folder.
    - **No login, no config, no network, no state.** The command works with an empty env and with a broken config file, in Trebi mode and outside Trebi. The root `Before` hook and `main` skip their config load for `skills` (`skills.Requested(os.Args)`). The `skills` command does not parse flags.
    - **Trebi mode.** In Trebi mode (`sdk.FromEnv()` gives `ok`) and in other managed modes, the program sets `OmitStandalone`. The output then leaves out the `standalone` commands, flags, topics, and the text between `<!-- standalone -->` and `<!-- /standalone -->`. The files on disk keep all text.
    - **Marks.** `hidden`: the reference never shows the node (`serve`, `skills`). `standalone`: the reference leaves out the node or flag in Trebi mode (`listen`, `auth set`, `--token`). `core`: 5 to 15 leaves that the guide shows with an example. A mark on a group applies to each node and flag under it. The reviewer of the entry checks the `core` choice.
    - **Layout and budgets.** `skill/SKILL.md` is at most 8192 bytes. `skill/references/<topic>.md` is at most 10240 bytes, with at most 10 topics and no sub-folders. A topic name matches `^[a-z][a-z0-9-]{0,31}$`, and `commands`, `export`, `ls`, `scan`, and `undo` are reserved. A topic name also differs from the skill name. Each topic has a one-line `description:` in its frontmatter, and `standalone: true` is optional. A relative link (`references/planning.md`) must name a file that exists; `skills` prints it as "run `<bin> skills planning`".
    - **No hand-written command list.** Do not write a list of the commands by hand. The reference comes from the program. A wrapper CLI documents its own commands, not the wrapped tool; it names the wrapped tool only for the login.
