---
description: Add the workspaces outside Trebi, pick the default workspace, the env vars, and the source layout.
standalone: true
---

# Set up slack-cli

Trebi adds the workspaces with the login of the connection. Do this setup only when you use `slack-cli` on its own.

## The config file

The credentials are in `~/.cli-tools/slack-cli/config.toml` (mode 0600), with one section for each workspace. For each value, the CLI uses the flag first, then the env var, then the file.

## Add a workspace

- `slack-cli auth import` reads each signed-in workspace of the Slack desktop app. It takes the session token (`xoxc-`) from Local Storage and the `d` cookie (`xoxd-`) from the Cookies database. It decrypts the cookie with the keyring of the system. macOS asks one time for the "Slack Safe Storage" key.
- `slack-cli auth slk` imports the tokens that gammons/slk saved.
- `slack-cli auth add [name] --token xoxb-...` saves a pasted OAuth token.
- `slack-cli auth add [name] --token xoxc-... --cookie xoxd-...` saves a session token and its cookie. Add `--app-token xapp-...` for Socket Mode.

```bash
slack-cli auth import
slack-cli auth add acme --token xoxb-1234 --set-default
```

The prefix gives the kind of token: `xoxp-` user, `xoxb-` bot, `xoxc-` session, and `xapp-` app-level. A session token can expire. When a call fails with an auth error, the CLI makes a new token from the cookie and saves it.

## Pick the workspace

```bash
slack-cli auth list
slack-cli auth use acme
slack-cli auth remove acme
```

- `auth list` shows the default workspace with `*`.
- `auth use <name>` sets the default workspace.
- `auth remove <name>` deletes a saved workspace.
- `auth test` calls `auth.test`. `auth show` prints the selected workspace with the token masked.
- `--workspace`/`-w` selects a workspace for one call: a name, a team id, a domain, or a team name.

## Env vars

- `SLACK_WORKSPACE`: the workspace, as `--workspace`.
- `SLACK_CLI_CONFIG`: the path of the config file.
- `SLACK_API_URL`: the address of the Web API.
- `SLACK_DEBUG`: print the HTTP details to stderr, as `--verbose`.

## Source layout

The source is `connectors/slack-cli` in `github.com/trebi-ai/trebi-connectors`. `scripts/build.sh [version] [output]` writes `build/slack-cli` and `build/slack-op`.

- `main.go`: the root command. It merges the hand-written `auth`, `api`, `listen`, `serve`, `op`, and `skills` with the noun groups of the spec.
- `cmd/`: `auth.go`, `api.go`, `listen.go`, `serve.go`, `op.go`, `skills.go`, `method.go` (the generic leaf), `resources.go` (the tree), `helpers.go`, `render.go`, and `common.go`.
- `internal/spec/`: `spec.json` (embedded) and its loader. `scripts/gen-spec.py` makes it again from `docs.slack.dev`.
- `internal/client/`: the Web API transport, the pages, and the name directory.
- `internal/config/`: the config load and save, and the workspace selection.
- `internal/localauth/`: the desktop session and cookie read, the keyring decrypt, the token mint, and the slk import.
- `internal/listen/`: the event sources (`ws`, `socket`, `poll`) and the filter.
- `internal/serve/`: the Trebi adapter: the event map, `search`, and `history`.
- `internal/fakeslack/`: the fake Web API and socket for `serve --sandbox` and the tests.
- `internal/output/`: the table and JSON output.
- `internal/skill/`: the copy of `catalog/slack/skill`. Run `go generate ./internal/skill` after a change to the catalog folder.

Do not edit `spec.json` by hand. Change `scripts/gen-spec.py` and run it again. Update `catalog/slack/skill` and `connectors/slack-cli/README.md` when the CLI surface changes.
