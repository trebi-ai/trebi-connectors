---
name: slack-cli
description: >
  Go CLI for the Slack Web API, covering the full method surface. Use to read
  and post messages, manage channels, upload files, add reactions, read and
  write canvases, search, manage users, user groups, pins, bookmarks,
  reminders, Do Not Disturb, emoji, workflows, apps, and Enterprise Grid admin.
  Reuses the Slack desktop app session (local auth, no app needed), or a pasted
  xoxp-/xoxb-/xoxc- token. Keeps several workspaces and switches with
  --workspace. `slack-cli listen` streams live events as JSON lines over the
  desktop client WebSocket, Socket Mode, or polling. `slack-cli serve` is the
  Trebi connector (trebi-connector/1). Authenticates with a
  session token (xoxc- + d cookie) or an OAuth token. Triggers: "slack",
  "slack-cli", "post to slack", "slack message", "read slack channel", "slack
  listen", "listen for slack messages", "slack dm", "slack upload file", "slack
  reaction", "slack search", "slack canvas", "slack channel list", "slack
  workspace", "slack auth".
---

# slack-cli: work in Slack

`slack-cli` calls the Slack Web API. Each API method has a command, so the CLI covers all of the API. The command tree comes from the official method reference of Slack.

```
slack-cli <noun> <method> [flags]
```

The output is a table. Add `-j` to get JSON, or `--raw` to get the full Slack response. Run `slack-cli skills commands` to see all commands. Add a command path to see its flags, for example `slack-cli skills commands chat post-message`.

## Workspaces

In Trebi, the person adds the workspaces with the Trebi login of the connection. The connection follows every workspace of the login. Do not log in.

<!-- standalone -->

Outside Trebi, import the workspaces of the Slack app one time with `slack-cli auth import`. To add a token, to set the default workspace, and for the env vars, read [setup](references/setup.md).

<!-- /standalone -->

- `slack-cli auth list` lists the workspaces. The default workspace has a `*`.
- `slack-cli auth test` makes sure that the token of the selected workspace works.
- `slack-cli auth show` prints the selected workspace. The token is masked.
- With more than one workspace, select one for each call with `-w`: a name, a team id, a domain, or a team name.

## Command shape

- Each API noun is a group. Each method is a kebab-case leaf: `chat.postMessage` is `chat post-message`. Some groups have short aliases. `slack-cli skills commands` shows them.
- Each method leaf has typed flags from the parameters of the method.
- `--data`/`-d` gives the full body as JSON, `@file`, or `-` for stdin. The typed flags merge over it.
- `--set key=value` sets one body field. You can use it more than one time.
- A method with pages has `--all`/`-a`. It follows the cursor and returns every item. `--max N` sets a limit.
- `--dry-run` prints the request and sends nothing.
- `blocks` and `attachments` are JSON strings, because the transport is form-urlencoded. Give a JSON value to the flag.
- A channel or user flag accepts an id, `#channel`, `@user`, or an email. The CLI finds the id in a cached directory. `--no-resolve` stops this.

## Read messages

```bash
slack-cli conversations list --all --json
slack-cli conversations read '#general' --limit 20
slack-cli conversations read '#general' --thread 1700000000.000100
```

- `conversations read` prints the messages with the names of the users. `--thread TS` reads the replies of a thread. `--oldest TS` and `--latest TS` set the time range.
- `conversations find [query]` and `users find [query]` search the cached lists of channels and users.
- `canvases read <canvas-id>` prints a canvas as Markdown.

## Post a message and react

```bash
slack-cli chat post-message --channel '#general' --text 'hello'
slack-cli chat post-message --channel '#general' --thread-ts 1700000000.000100 --text 'a reply'
slack-cli reactions add --channel C0123 --timestamp 1700000000.000100 --name thumbsup
```

## Upload a file

```bash
slack-cli files upload ./report.pdf --channel '#reports' --title 'Q3'
```

`files upload` uses the current upload flow of Slack (`getUploadURLExternal`, then `completeUploadExternal`). `--thread-ts` shares the file as a reply. `--initial-comment` posts a message with the file.

## Call a method by its API name

`slack-cli api <method>` calls each method of the Web API by its API name. `--param`/`-p key=value` sets one parameter. `--data`/`-d` gives the parameters as JSON. `--all` follows the cursor. For example, `slack-cli api users.list --all` lists all users.

## In a Trebi run

The connection gives events and two read-only operations: `search` and `history`. Each operation runs as `slack-op <name>`, with one JSON object on stdin and one on stdout.

```bash
echo '{"query":"in:#general deploy","limit":20}' | slack-op search
echo '{"room":"#general","limit":20}' | slack-cli op history
```

Read [Trebi events and operations](references/trebi.md).

<!-- standalone -->

To stream live events outside Trebi, read [listen](references/listen.md).

<!-- /standalone -->

## Notes for agents

- Run `slack-cli skills commands <path>` or `<command> --help` before you use a command. The output shows the exact flags.
- Use `--dry-run` to see a write request before you send it.
- Use `-j` when you parse the output.
- A session token (`xoxc-`) can expire. When a call fails with an auth error, the CLI makes a new token from the cookie and saves it.
