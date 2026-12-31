# connectors

The source of the programs that the catalog builds and hosts. `whatsapp-cli` and `discord-cli` are channels: they send and receive messages. `github-cli`, `linear-cli`, `notion-cli`, and `microsoft-todo-cli` watch things: they have subscriptions and webhooks, and send no messages. `mailbox` is an operations program: the daemon runs its `op` commands for agents and live sources, and its `serve` reports only the health of the account. `web-cli`, `host-cli`, and `axiom-cli` watch state by poll: a feed or a page, a Linux server over SSH, and the Axiom monitors. They send `state.changed` and `state.recovered` and have no channel. `slack-cli` reads Slack: it sends events and has read-only operations, but it does not send messages. `vnc-cli` controls the screen of another computer and watches it for changes. `plane-cli` watches Plane by poll: it sends work item, comment, intake, and customer changes, and has read-only operations. `bitwarden-cli` and `infisical-cli` are secret sources: they have no events and no channel, and they resolve, list, set, update, and delete secrets for Trebi. `browser-cli` is an operations program with no `serve`: the daemon runs its `run` command for one script on a page. Each other one is a normal CLI with its own commands, plus a `serve` command that speaks `trebi-connector/1` on stdin and stdout. The Trebi daemon starts `serve` from the `events.command` of the catalog entry. The SDK in `../sdk` does the protocol work. The skill of each CLI is in its catalog entry, and `<cli> skills` prints it.

| CLI | Module | Catalog entry |
|---|---|---|
| `whatsapp-cli` | `github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli` | `catalog/whatsapp` |
| `discord-cli` | `github.com/trebi-ai/trebi-connectors/connectors/discord-cli` | `catalog/discord` |
| `github-cli` | `github.com/trebi-ai/trebi-connectors/connectors/github-cli` | `catalog/github` |
| `linear-cli` | `github.com/trebi-ai/trebi-connectors/connectors/linear-cli` | `catalog/linear` |
| `notion-cli` | `github.com/trebi-ai/trebi-connectors/connectors/notion-cli` | `catalog/notion` |
| `microsoft-todo-cli` | `github.com/trebi-ai/trebi-connectors/connectors/microsoft-todo-cli` | `catalog/microsoft-todo` |
| `mailbox` | `github.com/trebi-ai/trebi-connectors/connectors/mailbox` | `catalog/gmail` |
| `web-cli` | `github.com/trebi-ai/trebi-connectors/connectors/web-cli` | `catalog/web` |
| `host-cli` | `github.com/trebi-ai/trebi-connectors/connectors/host-cli` | `catalog/host` |
| `axiom-cli` | `github.com/trebi-ai/trebi-connectors/connectors/axiom-cli` | `catalog/axiom` |
| `slack-cli` | `github.com/trebi-ai/trebi-connectors/connectors/slack-cli` | `catalog/slack` |
| `vnc-cli` | `github.com/trebi-ai/trebi-connectors/connectors/vnc-cli` | `catalog/vnc` |
| `plane-cli` | `github.com/trebi-ai/trebi-connectors/connectors/plane-cli` | `catalog/plane` |
| `bitwarden-cli` | `github.com/trebi-ai/trebi-connectors/connectors/bitwarden-cli` | `catalog/bitwarden` |
| `infisical-cli` | `github.com/trebi-ai/trebi-connectors/connectors/infisical-cli` | `catalog/infisical` |
| `browser-cli` | `github.com/trebi-ai/trebi-connectors/connectors/browser-cli` | `catalog/browser` |

Each CLI has `scripts/build.sh [version] [output]`. The catalog workflow runs it on each platform. The root `go.work` builds each CLI against the SDK in the same commit.

## Install a CLI with `go install`

With Go 1.26 or newer, install a CLI from the public repository:

```bash
go install github.com/trebi-ai/trebi-connectors/connectors/slack-cli@latest
```

Replace `slack-cli` with the folder of another CLI in the table. The program goes to `$(go env GOPATH)/bin`, usually `~/go/bin`. Add that folder to `PATH` if it is not there:

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

`@latest` builds the newest commit, because the CLIs have no release tags. Use `@<sha>` to pin a commit.

`slack-cli` also needs `slack-op` for its operations, and `plane-cli` needs `plane-op`. `go install` does not create them:

```bash
cp "$(go env GOPATH)/bin/slack-cli" "$(go env GOPATH)/bin/slack-op"
cp "$(go env GOPATH)/bin/plane-cli" "$(go env GOPATH)/bin/plane-op"
```

## Install a CLI on this computer

`install.sh <cli>` builds one CLI to `<cli>/build/<cli>` and links it into `/usr/local/bin`. Set `BIN_DIR` to use another folder. The script always builds again, so run it again after a `git pull` to update the CLI. It makes the link only when no file has that name. It does not replace a file or a link to another build.

```bash
connectors/install.sh vnc-cli
BIN_DIR=~/bin connectors/install.sh discord-cli
```

`slack-cli` also writes `slack-op` next to the program, and `plane-cli` writes `plane-op`. The script does not link them.

## serve

- `<cli> serve` runs the adapter. Stdout belongs to the protocol. Logs go to stderr.
- `<cli> serve --sandbox` runs the same adapter over a fake service in the same process, with no account. `scripts/validate.sh --conformance` checks it in CI.
- A secret source (`bitwarden-cli`, `infisical-cli`) wraps a program of this machine. Its sandbox needs the fake program of `scripts/fakes` first on PATH. In the sandbox the fake keeps its state under `TREBI_STATE_DIR`, and it starts locked (rbw) or logged out (infisical).
- State, cache, settings, and the two modes: each program follows "Adapter folder contract" in [`../AGENTS.md`](../AGENTS.md#adapter-folder-contract). The README of each CLI has "Use on its own" and "Use with Trebi".

## whatsapp-cli

- Login: the method `qr` (type `phone`). The QR code of each attempt is one `qr` step. The drawer shows it. The method is not available while a phone is linked.
- Events: `message`, `reaction`. A message that you send from the phone is an event with `sender.self: true`.
- Features: `rooms.list`, `rooms.open`, `history`, `replay`, `typing`, `seen`, `reactions`, `attachments.in`, `attachments.out`, `attachments.get`, `replies`.
- `text` is the message text, the caption of a file, or the text of a button or list reply. The store keeps `reply_to_id`, so `history` and `replay` keep the reply chain.
- Limits: `max_text` 65536, formats `[text]`.
- `serve` holds the store lock and the WhatsApp connection. The send commands of the CLI forward to it over the store socket, as they do with `listen`.
- `seen` sends a read receipt. `typing` sends the composing state.
- `history` and `replay` read the local store. `replay` returns `complete: false` when the cursor id is not in the store.
- Inbound attachments up to 100 MiB are downloaded into the store. The event gives the absolute local `path`.
- `attachments/get` returns the file of a stored message. The attachment id is the message id. When the file is not on disk, the adapter downloads it again into the store.

Features that it does not have:

- `threads`, `threads.create`, and `threads.archive`: WhatsApp has no threads. A reply is `reply_to`. The daemon follows `reply_to` to the root of the conversation.
- `edit`: whatsmeow can send an edit, but the store has no edit history and the plan does not ask for it. Add it when a use needs it.

Warning: whatsapp-cli uses the WhatsApp Web protocol. WhatsApp can ban an account that uses it.

## discord-cli

- Token: the `DISCORD_TOKEN` input. There is no interactive login. A missing token gives status `auth_required` with reason `missing_input`. A revoked token gives reason `revoked`.
- The bot needs the Message Content intent in the Discord developer portal. Without it, the gateway closes with code 4014, and the status is `error` with a message that tells you to turn it on.
- Events: `message`, `reaction`. A message in a thread has the parent channel as `room` and the thread as `thread`.
- Features: `rooms.list`, `rooms.open`, `threads`, `threads.create`, `threads.archive`, `history`, `replay`, `typing`, `seen`, `reactions`, `edit`, `attachments.in`, `attachments.out`, `attachments.get`, `replies`.
- `text` is the content, then the readable parts of each embed: author, title, description, each field as `<name>: <value>`, and footer. `data.embeds` has the full embeds. `data.reactions` lists the reactions on the message as `[{emoji, count, me}]`; `me` is true when the bot reacted too. `sender.bot` is true for a bot or a webhook.
- Limits: `max_text` 2000, formats `[markdown]`.
- `seen`: Discord has no read receipt for bots. `seen` adds the 👀 reaction.
- `replay` covers messages only, not reactions. It reads the channels and the active threads that had activity after the cursor. It reads a DM only when the DM is known: a bot cannot list its DMs, so the adapter keeps each DM that it sees in its state.
- `rooms.list` lists the guild text and announcement channels and the known DMs.
- Outbound attachments are at most 25 MiB each.
- `threads/archive` archives the thread. A new message in the thread opens it again.
- `attachments/get` reads the message again for a new link, because a Discord file link expires. It downloads the file into `TREBI_CACHE_DIR` at `attachments/<message>/<attachment>/<name>`, at most 25 MiB. A file that is in the cache with the same size is not downloaded again.

## slack-cli

- Login methods: `desktop` and `slk` (existing) show one `Workspaces` field with a choice for each signed-in workspace; the saved workspaces are preselected, or all when none is saved. `token` (xoxp-/xoxb-) and `session` (xoxc- and the `d` cookie) are key methods of the adapter. Each method checks the token with `auth.test` and adds or replaces workspaces. `auth/logout` removes all workspaces.
- The connection follows every workspace in `config.toml` in the login folder (`TREBI_LOGIN_DIR` for a separate login, else `~/.cli-tools/slack-cli`). With no workspace, the status is `auth_required` with reason `logged_out`. `status` and `auth/status` have one row in `accounts` per workspace. When Slack rejects one workspace, the others keep running, and the status is `auth_required` with the message "Slack rejected the login for <team>. Log in again."
- A workspace with a xoxp-/xoxb- token gives actions only. Its account row says "Live events need the Slack app login or a browser session."
- Events: `message`, `mention`, `message.edited`, `message.deleted`, `reaction`, `channel.join`. A message that names you is a `message` and a `mention`. The message id is `<team>/<channel>/<ts>`, and the room id is `<team>/<channel>`.
- Features: none. The connector does not send messages.
- Operations: `search` and `history`, as `slack-op <name>` with a JSON input on stdin. `slack-op` is a copy of `slack-cli` that `scripts/build.sh` writes next to the program, because an operation program must not also be a run command.
- A session token can expire. `serve` makes a new one from the cookie and saves it in the login folder. A CLI command in a job does not write the state.
- `serve --sandbox` runs the adapter over `internal/fakeslack`, a fake Web API and socket in the same process.

Warning: slack-cli uses the session of the Slack app on this computer. Slack does not support this officially.

## plane-cli

- Login: the "API key" input (`PLANE_API_KEY`), a Plane personal access token. A key works only in the workspace that made it, so one connection watches one workspace. A missing key or a missing "Projects" input gives `auth_required` with reason `missing_input`. A key that Plane rejects gives reason `revoked`.
- The input `PLANE_PROJECTS` selects the projects as `<workspace>/<project>`, separated by commas. `<workspace>/*` selects every project of the workspace. `PLANE_HOST` is the address of a Plane server of your own. `PLANE_POLL_INTERVAL` is the time between two checks (default 60s).
- Events: `work_item.created`, `work_item.updated`, `work_item.state_changed`, `comment.created`, `intake.created`, `intake.accepted`, `intake.declined`, `intake.duplicate`, `intake.snoozed`, and `customer.updated`. The room id is `<workspace>/<project>`. A customer event has the workspace as its room.
- Features: none. The connector does not send messages.
- Operations: `search`, `get`, and `list`, as `plane-op <name>` with a JSON input on stdin. `plane-op` is a copy of `plane-cli` that `scripts/build.sh` writes next to the program, because an operation program must not also be a run command.
- The first start saves the current state and sends no event. `plane-state.json` in the state folder keeps the cursors.
- `serve --sandbox` runs the adapter over `internal/fakeplane`, a fake Plane API in the same process with one scripted change each second.

## bitwarden-cli

- Secret source for the Bitwarden vault that `rbw` has open on this machine. `rbw` must be installed and logged in. The program never runs `rbw login`.
- Login: `existing`, "Uses the login of this machine". It lists `login.home` and uses the default `rbw` login. `auth/begin` runs `rbw unlock`, and the prompt of `rbw` opens on this machine. A locked vault gives `auth_required` with reason `locked`. The program asks `rbw unlocked` before each call, because a locked `rbw` opens a prompt on any other command. It checks the lock every 30 s.
- Ref: `Folder/Item#field`. The field is `password` (default), `username`, `notes`, or the name of a custom field. A ref with no match goes into `missing`.
- `resolve` reads each value through the `rbw` agent with `rbw get`. `list` runs `rbw list` once, then filters by scope, folder, and query, and cuts the page in the program. The page token is the last ref in base64.
- `set`, `update`: `rbw add` and `rbw edit` open an editor on a temp file. The program starts `rbw` with itself as the editor through a link named `bitwarden-editor`. The value goes through a pipe on file descriptor 3, never on argv or in the env. `rbw` can change only the password and the notes. The program runs `rbw sync` after each write. `delete` runs `rbw remove`.
- `serve --sandbox` needs the fake `rbw` of `scripts/fakes/rbw` on PATH. `validate.sh` puts it there.

## infisical-cli

- Secret source for the Infisical projects that the login of this machine reaches. `infisical` must be installed and logged in. The program never runs `infisical login`.
- Login: `existing`. `auth/begin` waits until the user logs in with `infisical login` on this machine. The optional input `INFISICAL_DOMAIN` sets the server (EU Cloud or your own). A login that ended gives `auth_required` with reason `logged_out`.
- Ref: `project/env/path/NAME`. `_` is the root path, for example `ocral/dev/_/MAC_PASSWORD`. The project is the slug, the name, or the id. The secret has one value and no fields.
- `resolve` groups the refs by project, env, and path, and runs one `infisical export -f json` for each folder. `list` runs `infisical secrets --recursive -o json` for each environment, and drops the values at once. A scope or folder (`project`, `project/env`, `project/env/path`) holds the folders below it. `_` holds the root only.
- `set`, `update`: the value goes to a file of mode 0600 in a private folder under the state folder, `infisical secrets set NAME=@file` reads it, and the file is removed after the call. `delete` runs `infisical secrets delete --type shared`.
- `serve --sandbox` needs the fake `infisical` of `scripts/fakes/infisical` on PATH. `validate.sh` puts it there.

## Connectors that watch things

These four CLIs have the `subscriptions` feature, and the `webhooks` feature for a connection with a hosted hook (Trebi Cloud). Without a hook, each one checks the platform at an interval and reports the mode `poll`. `CONTRIBUTING.md` has the rules in "Watch things".

| CLI | Login | Form | Modes | Signature |
|---|---|---|---|---|
| `github-cli` | `device_code`, or the "Personal access token" input | `repository` (dynamic, room) | `api`, `poll` | `x-hub-signature-256` with the hook secret |
| `linear-cli` | the "API key" input | `team` (dynamic, room), `resources` (choices, multiple) | `api`, `poll` | `linear-signature` with the webhook secret |
| `notion-cli` | the "Integration secret" input | none | `manual`, `poll` | `x-notion-signature` with the verification token |
| `microsoft-todo-cli` | `device_code` | `list` (dynamic, room) | `api`, `poll` | `clientState` in the body, with a `validationToken` handshake |

## github-cli

- Login: the device flow with the Trebi GitHub OAuth app, scopes `repo` and `admin:repo_hook`. The build sets the app id with `TREBI_GITHUB_CLIENT_ID`. The token goes to `auth.json` in the state folder. The "Personal access token" input wins over the login.
- Events: `push`, `pull_request`, `pull_request_review`, `issues`, `issue_comment`, `release`, `workflow_run`. The room is the repository. The thread of an issue or a pull request is its number.
- Sync with a hook: one GitHub webhook for each repository, with the union of the event types of its subscriptions. The adapter keeps its hooks in `github-hooks.json` and deletes the ones that no subscription uses. 403 or 404 gives the state `error` with "Trebi needs admin access to <repo>".
- Sync without a hook: the adapter reads `GET /repos/{repo}/events` with `If-None-Match`, at least every 60 s. The first read only finds the position. A poll event id starts with `poll:`.
- `webhook/receive` checks `x-hub-signature-256` against the current secret and the last three secrets. A `ping` gives no event.

## linear-cli, notion-cli, and microsoft-todo-cli

The README of each CLI has the details: the GraphQL webhook of Linear, the manual setup of a Notion integration webhook, and the Graph subscriptions of Microsoft To Do, which expire and renew.

## mailbox

- Login: the address and an app password, as the inputs `MAILBOX_ADDRESS` and `MAILBOX_PASSWORD`. There is no interactive login. A refused password gives status `auth_required` with reason `revoked`. A network fault gives status `error`.
- `--provider gmail` (also `icloud`, `fastmail`, `outlook`) sets the hosts and the folders. The manifest has no fixed env, so the catalog entry puts the flag in `events.command` and in the command of each operation.
- Operations: `search`, `read`, `draft`, and `send`, as `mailbox op <name>` with a JSON input on stdin and a JSON output on stdout.
- `serve` has no channel, no events, and no features. It checks the login every 5 minutes and sends a `status` when the result changes.
- `serve --sandbox` runs the adapter over `internal/fakemail`: an IMAP server (`imapmemserver`) and an SMTP server in the same process, both with TLS.

## web-cli, host-cli, and axiom-cli

These three programs poll and send events. They have no channel and no login step: the inputs hold the values. Each sends `state.changed` and `state.recovered`, with `data.key`, `data.old`, and `data.new`.

- `web-cli`: `entry` for each new entry of an RSS or Atom feed, and `state.changed` when the text of a page or of a CSS selector changes (`sdk.StateWatcher`). The minimum interval is 10 minutes.
- `host-cli`: `sample` at each check, with the numbers in `data.metrics`, and `state.changed` and `state.recovered` from `sdk.StateWatcher` for `reachable`, the CPU, memory, and disk limits, and each failed systemd service. It logs in over SSH with a key or an agent socket.
- `axiom-cli`: `state.changed` when a monitor triggers and `state.recovered` when it resolves, from the monitor history.

The README of each CLI has the details.

## vnc-cli

`vnc-cli` is a Go port of vncdotool. It controls the screen of another computer over VNC and keeps one connection open in a background session. Its package `vnc` is a public RFB client that perception imports by pseudo-version.

- `serve` holds the connection and listens on `vnc.sock` in the state folder. A command in a job sends its work to that socket.
- `serve` watches the areas of the screen and sends `screen.changed`, `screen.stable` (with a PNG of the area), `clipboard.changed`, `bell`, and `screen.resized`, and `state.changed` and `state.recovered` for the key `reachable`.
- A failed login gives `auth_required` and stops the connection, so that the server does not block the address.
- `serve --sandbox` runs the adapter over `vnc/vnctest`, a fake RFB server in the same process.

## browser-cli

- Operation: `run_script`, as `browser-cli run` with a JSON input on stdin. It opens a page in a new tab of the browser of this machine, runs a script on it, and closes the tab, also after an error, a timeout, and a signal.
- Login: none of its own. The page uses the logins of the browser. When the script calls `loginNeeded()`, the program ends with exit code 77, and Trebi asks the user to log in.
- Unknown end: when the page changes or the browser closes after the script started, the program ends with exit code 76, and Trebi does not run the script again.
- The input `BROWSER_ADDRESS` is the debugging address of the browser. The program accepts a loopback address only.
- No `serve`, no events, and no state.

Warning: browser-cli can do everything that the user can do on the sites where the browser is logged in.

## Build and test

```bash
cd connectors/discord-cli && go test ./...
cd connectors/whatsapp-cli && CGO_ENABLED=1 go test -tags sqlite_fts5 ./...
cd connectors/github-cli && go test -race ./...
cd connectors/mailbox && go test -race ./...
cd connectors/slack-cli && go test -race ./...
cd connectors/plane-cli && go test -race ./...
cd connectors/bitwarden-cli && go test -race ./...
cd connectors/infisical-cli && go test -race ./...
cd connectors/browser-cli && go test -race ./...
```

## Release

Bump the `version` of the catalog entry in the same PR as the CLI change. The catalog workflow builds and publishes the program when the PR merges. See "Programs from `connectors/`" in `../README.md`.
