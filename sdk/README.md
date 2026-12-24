# Trebi connector SDK for Go

`github.com/trebi-ai/trebi-connectors/sdk` is the Go SDK for the `trebi-connector/1` protocol. The protocol is JSON-RPC 2.0, one JSON object per line, over the stdin and stdout of one long-lived adapter process. The Trebi daemon starts the process from the `events.command` of a connector manifest.

The module depends only on the Go standard library. Tags are `sdk/vX.Y.Z`. The v1 API has a compatibility promise.

## What the SDK does for you

- It reads and writes the frames. A line is at most 4 MiB. A longer input line ends `Serve` with `ErrLineTooLong`. A longer event or result is refused.
- It answers `ping` and `shutdown`. After `shutdown`, it cancels the context of the adapter and returns within 3 s.
- It holds every event and status until the daemon sends `initialized`. Then it sends the first `status` and starts `Runner.Run`.
- It drops a second `messages/send` with the same `key`. The keys stay in `$TREBI_STATE_DIR/trebi-sdk-sent.jsonl` (the newest 10000 keys), so a restart does not send a message twice.
- It checks `limits.max_text` before it calls `Send`.
- It maps errors to the seven codes of the protocol. Return a typed `*sdk.Error` to choose the code. A timeout or a network error becomes `transient`. Any other error becomes `permanent`.
- It builds the feature list from the interfaces the adapter implements. A request for a feature that is not in the list answers `unsupported`.
- It runs login flows. It answers `auth/methods` from `LoginMethods` and checks the list. It picks the method of `auth/begin`: an empty method is the first available one, and an unknown or unavailable method answers `invalid`. It assigns the flow id, answers `auth/begin` with the first step, sends the later steps, and sends `auth/done` and the status changes. It checks the values of `auth/submit` against the step: each field of an `input` step has a value, a field without `multiple` has one value, and a pick list gets only its choices. The reply to `auth/submit` goes out before `auth/done`.
- It reports a missing input. See "Trebi mode".

## Trebi mode

The daemon gives each connection two folders. `TREBI_STATE_DIR` holds durable data. `TREBI_CACHE_DIR` holds data that the program can build again. `sdk.FromEnv()` reads them. `ok` is true when `TREBI_STATE_DIR` is set: the program is then in Trebi mode. The full rules are in "Adapter folder contract" in `../AGENTS.md`.

- `Serve` reads the folders from the env. `sdk.WithStateDir(dir)` and `sdk.WithCacheDir(dir)` replace them, for example in tests.
- An adapter that implements `FolderUser` gets the folders in `UseFolders(t)` before the first request.
- When a required input is not set, return `sdk.MissingInput{Name: "DISCORD_TOKEN", Label: "Bot token"}` from `Initialize`. `Serve` answers `initialize`, sends `status` `auth_required` with reason `missing_input`, and does not start `Runner.Run`. The process stays alive and answers `ping`, `auth/status`, and `shutdown`. Each other request answers `auth_required`. The daemon then shows the setup form and does not restart the program in a loop.

## Skills

The package `github.com/trebi-ai/trebi-connectors/sdk/skills` is the `<bin> skills` command of a connector program. It prints the index of the skill and its sub-files (`SKILL.md` and `references/*.md`), one skill or one sub-file, and a command reference that it makes from the command tree of the program. It uses no CLI library and no YAML library. The contract is rule 12 of "Adapter folder contract" in `../AGENTS.md`.

```go
s := &skills.Skill{
	Bin:            "example-cli",
	Name:           "",             // empty: the name of the guide front matter, else Bin
	Version:        version,
	Files:          skill.Files(),  // SKILL.md and references/*.md
	Root:           skillTree(app), // a converter below
	Marks:          skills.Marks{"serve": {skills.Hidden}, "listen": {skills.Standalone}, "--token": {skills.Standalone}, "item create": {skills.Core}},
	OmitStandalone: trebiMode,      // _, ok := sdk.FromEnv()
}
err := s.Run(w, args) // args: the words after `skills`
```

- `Run` gives the standard forms: `<bin> skills` prints the index, `<bin> skills <name>` prints the guide, `<bin> skills <name>/<FILE>` prints one sub-file (for example `<name>/references/<topic>.md`), and `<bin> skills <topic>` stays as the short alias for `<name>/references/<topic>.md`. `commands [path...]` prints the command reference. `--setup <dir>` writes pointer skills and `--export <dir>` writes the full text. It parses its own arguments: `[--raw] [--json] [-h|--help] [--setup <dir> | --export <dir> | <name> | <name>/<FILE> | <topic> | commands [path...]]`. The CLI command must not parse flags.
- `SkillName` gives the name of the skill: `Name`, else the `name` of the guide front matter, else `Bin`. A name must match `^[a-z0-9][a-z0-9-]{0,63}$`.
- `Validate` loads the files and checks the layout, the topic names, the topic frontmatter, the `<!-- standalone -->` blocks, the relative links, and the mark keys. It refuses a topic with a name in `Reserved` (`commands`, `export`, `ls`, `scan`, `undo`) or with the skill name. It does not check the sizes; `catalogctl` checks them against `MaxGuideSize`, `MaxTopicSize`, and `MaxTopics`.
- `Topics` lists the topics. `Doc` gives the value of `--json`: `{bin, name, version, topics, commands}`, with all nodes and their effective marks.
- `Export(files, dir, name)` writes `SKILL.md` and `references/*.md` byte for byte into `<dir>/<name>/`, and deletes each other `*.md` in `<dir>/<name>/references/`. It changes nothing outside `<dir>/<name>/`.
- `Pointer()` gives the pointer bytes of the standard format. `Setup(dir)` writes them to `<dir>/<name>/SKILL.md` through a temporary file and a rename, and removes each `*.md` in `<dir>/<name>/references/`. `<dir>` is a skills folder; the SDK knows nothing of harness paths.
- `Requested(os.Args)` is true for `<bin> skills`. Use it in `main` to skip a config load.
- When `skills` prints a file, it changes each relative link to a topic into "run `<bin> skills <topic>`" and a link to `SKILL.md` into "run `<bin> skills <name>`".

`--setup <dir>` is the primary way to install the skill. It writes a small pointer skill with the name, the description of the guide front matter as it is, and a table of the `<bin> skills ...` commands. The pointer has no version, no size, and no date, so an upgrade of the program gives the same bytes unless a sub-file or a description changes. The agent runs the program for the live text. The catalog `skill/` folder is the only edited copy. The pointer must agree with it: the same name, the same description, and the same topics. `--export <dir>` writes the full text for an offline copy.

```markdown
---
name: example-cli
description: Use example-cli.
---

# example-cli

The `example-cli` CLI holds the full skill text for its own version. This file is only a pointer.

Before you use `example-cli`, run the command for the task and follow its output. Do not work from memory.

| Task | Command |
|---|---|
| Guide: setup and the main commands | `example-cli skills example-cli` |
| Plan the work. | `example-cli skills example-cli/references/planning.md` |
| All commands and flags | `example-cli skills commands` |

- Run `example-cli skills` to list all skills with their sub-files.
- A link such as `[<FILE>](<FILE>)` in the output means `example-cli skills example-cli/<FILE>`.
- If the `example-cli` command is not found, ask the user to install it.
```

`Marks` maps a key to its marks. A key is a path of command names from the root, with one space between names (`"work-item comment create"`). A flag key ends with the long flag (`"--api-key"` for a root flag, `"listen --since"`). A mark on a group applies to each node and flag under it.

| Mark | Effect |
|---|---|
| `hidden` | The reference never shows the node or flag, for example `serve` and `skills`. `Command.Hidden` has the same effect. |
| `standalone` | The reference does not show the node or flag when `OmitStandalone` is true, for example `listen`, `auth set`, and `--token`. |
| `core` | The guide must show the command with an example. Pick 5 to 15 leaves. |

`--json` always gives the full tree, also the hidden and standalone nodes, with their marks. The consumer filters the tree.

### Convert the command tree

Copy the converter for your CLI library into the program. Each converter skips the `help` and `completion` commands, the `help` and `version` flags, and the hidden flags. `TestSkills` in the program and the catalog checks find a bad converter.

urfave/cli v2:

```go
func skillTree(app *cli.App) skills.Command {
	return skills.Command{
		Name: app.Name, Usage: app.Usage, ArgsUsage: app.ArgsUsage,
		Flags: skillFlags(app.Flags), Commands: skillCommands(app.Commands),
	}
}

func skillCommands(cmds []*cli.Command) []skills.Command {
	var out []skills.Command
	for _, c := range cmds {
		if c.Name == "help" || c.Name == "completion" {
			continue
		}
		out = append(out, skills.Command{
			Name: c.Name, Aliases: c.Aliases, Usage: c.Usage, ArgsUsage: c.ArgsUsage, Hidden: c.Hidden,
			Flags: skillFlags(c.Flags), Commands: skillCommands(c.Subcommands),
		})
	}
	return out
}

func skillFlags(flags []cli.Flag) []skills.Flag {
	var out []skills.Flag
	for _, f := range flags {
		names := f.Names()
		if names[0] == "help" || names[0] == "version" {
			continue
		}
		if v, ok := f.(cli.VisibleFlag); ok && !v.IsVisible() {
			continue
		}
		sf := skills.Flag{Name: names[0], Aliases: names[1:]}
		if d, ok := f.(cli.DocGenerationFlag); ok {
			sf.Usage, sf.TakesValue = d.GetUsage(), d.TakesValue()
		}
		if r, ok := f.(cli.RequiredFlag); ok {
			sf.Required = r.IsRequired()
		}
		out = append(out, sf)
	}
	return out
}
```

urfave/cli v3 (`skillFlags` is the same as for v2):

```go
func skillTree(c *cli.Command) skills.Command {
	return skills.Command{
		Name: c.Name, Aliases: c.Aliases, Usage: c.Usage, ArgsUsage: c.ArgsUsage, Hidden: c.Hidden,
		Flags: skillFlags(c.Flags), Commands: skillCommands(c.Commands),
	}
}

func skillCommands(cmds []*cli.Command) []skills.Command {
	var out []skills.Command
	for _, c := range cmds {
		if c.Name != "help" && c.Name != "completion" {
			out = append(out, skillTree(c))
		}
	}
	return out
}
```

cobra. Each command gets the flags that it defines, persistent or not (`LocalFlags`). A persistent flag thus shows on the command that defines it, and not again on each child. The words of `Use` after the first word become `ArgsUsage`.

```go
func skillTree(c *cobra.Command) skills.Command {
	t := skills.Command{Name: c.Name(), Aliases: c.Aliases, Usage: c.Short, Hidden: c.Hidden}
	if _, args, ok := strings.Cut(c.Use, " "); ok {
		t.ArgsUsage = strings.TrimSpace(args)
	}
	t.Flags = skillFlags(c.LocalFlags())
	for _, sub := range c.Commands() {
		if sub.Name() != "help" && sub.Name() != "completion" {
			t.Commands = append(t.Commands, skillTree(sub))
		}
	}
	return t
}

func skillFlags(fs *pflag.FlagSet) []skills.Flag {
	var out []skills.Flag
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || f.Name == "version" {
			return
		}
		sf := skills.Flag{Name: f.Name, Usage: f.Usage, TakesValue: f.NoOptDefVal == ""}
		if f.Shorthand != "" {
			sf.Aliases = []string{f.Shorthand}
		}
		if req := f.Annotations[cobra.BashCompOneRequiredFlag]; len(req) > 0 && req[0] == "true" {
			sf.Required = true
		}
		out = append(out, sf)
	})
	return out
}
```

`.claude/skills/connector-authoring/SKILL.md` ("The `skills` command") has the `internal/skill` package, the `skills` command, and the test.

## The adapter

```go
type Adapter interface {
	Initialize(ctx context.Context, in sdk.InitializeParams) (sdk.InitializeResult, error)
}
```

Add the optional interfaces for the features you have:

| Interface | Feature | Methods |
|---|---|---|
| `Sender` | (core) | `messages/send` |
| `RoomLister` (+ `RoomGetter`) | `rooms.list` | `rooms/list`, `rooms/get` |
| `RoomOpener` | `rooms.open` | `rooms/open` |
| `ThreadLister` | `threads` | `threads/list` |
| `ThreadCreator` | `threads.create` | `threads/create` |
| `ThreadArchiver` | `threads.archive` | `threads/archive` |
| `Historian` | `history` | `messages/history` |
| `Replayer` | `replay` | `events/replay` |
| `Typer` | `typing` | `typing` |
| `Seer` | `seen` | `messages/seen` |
| `Reactor` | `reactions` | `reactions/add` |
| `Unreactor` | `reactions.remove` | `reactions/remove` |
| `Editor` | `edit` | `messages/edit` |
| `AttachmentGetter` | `attachments.get` | `attachments/get` |
| `StatusReporter` | | `auth/status` and the first `status` |
| `Authenticator` | `setup.login` | `auth/methods`, `auth/begin`, `auth/submit`, `auth/cancel`, `auth/logout` |
| `Subscriber` | `subscriptions` | `subscriptions/options`, `subscriptions/sync` |
| `SubscriptionSubmitter` | `subscriptions` | `subscriptions/submit` |
| `WebhookReceiver` | `webhooks` | `webhook/receive` |
| `SecretResolver` | `secrets.resolve` | `secrets/resolve` |
| `SecretLister` | `secrets.list` | `secrets/list` |
| `SecretSetter` | `secrets.set` | `secrets/set` |
| `SecretUpdater` | `secrets.update` | `secrets/update` |
| `SecretDeleter` | `secrets.delete` | `secrets/delete` |
| `Runner` | | receives the `Emitter` after `initialized` |

The features `attachments.in`, `attachments.out`, and `replies` have no method. Put them in `InitializeResult.Features`. Declare `replies` when the adapter sets `reply_to` on an inbound quoted reply and honours `SendParams.ReplyTo` on send. When `Features` is not empty, the SDK keeps only the listed features that the adapter can serve, in the listed order. When it is empty, the SDK lists every method feature the adapter implements. Without `RoomGetter`, the SDK answers `rooms/get` from the pages of `ListRooms`.

`GetAttachment` writes the file inside `TREBI_STATE_DIR` or `TREBI_CACHE_DIR` and returns it with an absolute `Path`. Get a fresh platform link for the download, because a link in an old event can expire. A missing message or file returns `sdk.NotFound`.

A vault adapter returns `sdk.Locked(msg)` when the vault is locked, and sends `Emitter.Status` with `State: StateAuthRequired` and `Reason: ReasonLocked`. The wire error is `auth_required`. The SDK sets the `secrets/list` limit to 25 when it is not set and caps it at 100 before it calls `ListSecrets`. An adapter never writes a secret value to stdout, stderr, or its state folder.

## Log in

A connector lists its ways to log in under `setup.login` in the manifest. Each entry has an `id` and a `type`: `existing` (a login that is on this computer), `browser`, `phone`, or `key`. A method with `input` belongs to the daemon: the daemon asks for that secret input itself. The adapter owns each method with no `input`, and it implements `Authenticator`:

```go
type Authenticator interface {
	StatusReporter
	LoginMethods(ctx context.Context) ([]sdk.LoginMethod, error)
	BeginAuth(ctx context.Context, method string, steps sdk.StepSink) error
	SubmitAuth(ctx context.Context, flowID string, fields map[string]sdk.Value) error
	Logout(ctx context.Context) error
}
```

- `LoginMethods` returns the live state of each adapter method, with the same ids and types as the manifest. Set `Available: false` and a `Reason` that a person can read when a method cannot run now, for example "No Slack app is on this computer.".
- `BeginAuth` gets the id of one available method. It sends each step with `steps.Step` and returns at the end of the flow. Return nil for a good login.
- A step of kind `input` has `Fields`. A field can have a `URL` where the user gets the value, `Choices` for a pick list, `Multiple` for more than one pick, and a `Default`. A step of kind `url` can have `Fields` for a pasted answer, when the page cannot come back to the program.
- `SubmitAuth` gets the answer to the last step with fields. A `sdk.Value` is a list of strings; `v.String()` returns the first one.
- `AuthState.Accounts` has one row per account of a connection that follows several accounts. One account can need a login while the others run. The SDK puts the rows into `status` and `auth/status`.

## Watch things

A connector with `events.subscriptions` in its manifest lets a user watch things in the platform, for example a repository or a team. `../CONTRIBUTING.md` ("Watch things") has the manifest block, and the skill has the full steps.

- `InitializeParams.Webhook` is the hosted hook of the connection: `URL` and `Secret`. It is nil when the user has no Trebi Cloud link. Then each subscription uses `poll` or `stream`.
- `Subscriber.Options` answers the options of one dynamic field. `OptionQuery.Values` has the current form, because one field can depend on another.
- `Subscriber.Sync` gets the full list of subscriptions each time. Make the platform match it: create what is new, update what changed, and delete what is gone. Return one `SubscriptionState` for each subscription, in the same order. The SDK refuses a result with other ids or another order.
- `SubscriptionSubmitter.SubmitSubscription` takes the answers of a person for one `action_required` subscription. Without it, `subscriptions/submit` answers `unsupported`, and the manifest must not list the mode `manual`.
- `WebhookReceiver.ReceiveWebhook` turns one delivery into events. Send them with `sdk.EmitterFrom(ctx)`. Check the signature first, and return `sdk.Invalid` when it is bad. The daemon drops an `invalid` delivery and does not retry it. A request with `Handshake: true` was already answered by the cloud; make no event for it.
- `WebhookRequest.Header(name)` reads one header. `VerifyHMAC(secret, header, prefix, sha256.New, sdk.EncodingHex)` checks the common form `<prefix><HMAC of the body>`, for example `sha256=<hex>`. It compares in constant time. A platform with another form (Slack, Zoom, Trello) checks in the adapter.
- `Emitter.SubscriptionsChanged()` asks the daemon for a new sync, for example when a manual setup gets a code from the platform.
- `Subscription.Value(field)` returns the first value of a field.

## Event fields

- `text` is what a person sees. Put the message body first. Then add the readable parts of rich content (embeds, blocks, captions), one part per line. Never put raw JSON in `text`. Put the structured content in `data`, for example `data.embeds`.
- `reply_to` is the id of the message that this message quotes or answers. The daemon follows it to the root of the conversation.
- `sender.bot` is true when a bot or a webhook wrote the message. The trigger key `from` reads it. When an adapter does not set it, the daemon treats each sender as a person.

## Watch a state

Many sources are a state, not a stream: a web page, a server, a CI status. `sdk.StateWatcher` keeps the last value of each key per room and emits an event only on a change.

```go
w, err := sdk.NewStateWatcher(t.StateDir, e) // in Run; "" keeps the values in memory
err = w.Observe(room, "title", title)
err = w.Observe(room, "cpu", cpu, sdk.Above(90), sdk.WithText(func(typ string, c sdk.StateChange) string {
	return "CPU " + string(c.New) + "%"
}))
```

- `Observe(room, key, value, opts...)` encodes `value` as JSON and compares it with the last value of the key in the room. The same value emits nothing.
- Without a threshold, a new value emits `state.changed`. The first value of a key emits nothing.
- `sdk.Above(n)` and `sdk.Below(n)` need a number. Only a crossing emits: `state.changed` when the value goes past the limit, once, and `state.recovered` when it comes back. A first value that is already past the limit emits `state.changed`. A key can have more than one threshold, and each crossing emits one event.
- A threshold can change between calls, for example when the user sets a new limit. An open breach then moves to a new threshold with the same operator when the value is past it. Otherwise the breach emits `state.recovered` with the old threshold. A threshold that a call no longer gives also recovers.
- `Retain(keep, opts...)` drops each key and each room that `keep` does not list. `keep` maps a room id to its keys. Call it after a full pass of `Observe` calls, so a removed disk or page does not stay in the state. A dropped key with an open breach emits `state.recovered` with `new` `null`. Only `WithText` of `opts` has an effect.
- `data` is `{"key", "old", "new", "threshold"?}`. `old` is `null` for a first value. `threshold` is `{"op": "above"|"below", "value": n}`.
- `sdk.WithText(f)` sets `text`. Without it, `text` is empty.
- The values stay in `$TREBI_STATE_DIR/trebi-sdk-state.json`, so a restart does not emit each key again. When an emit fails, `Observe` returns the error and keeps the old value, so the next `Observe` tries again. The event id comes from a random epoch of the state file, the room, the key, and a count per key. An emit again after a crash has the same id, and the daemon drops the copy. A new state file gets a new epoch, so its ids never repeat the ids of a lost file.
- Declare `sdk.EventStateChanged` and `sdk.EventStateRecovered` in `InitializeResult.Events`.

## Read a conversation

The CLI of a channel connector has a history command. The command reads the messages of a room or a thread with `--before`, `--after`, and `--limit`. A run uses it to read the earlier messages of a conversation. The skill of the connector has a section "Read a conversation" that shows the command.

## A minimal channel

```go
type echo struct{}

func (echo) Initialize(ctx context.Context, in sdk.InitializeParams) (sdk.InitializeResult, error) {
	return sdk.InitializeResult{
		Adapter: sdk.AdapterInfo{Name: "echo", Version: "0.1.0"},
		Events:  []sdk.EventDecl{{Type: "message"}},
		Limits:  sdk.Limits{MaxText: 4000, Formats: []string{sdk.FormatText}},
	}, nil
}

func (echo) Send(ctx context.Context, m sdk.SendParams) (sdk.SendResult, error) {
	return sdk.SendResult{MessageID: "m1"}, nil
}

func (echo) Run(ctx context.Context, e sdk.Emitter) error {
	// Connect to the platform, then call e.Event for each new message.
	<-ctx.Done()
	return nil
}

func main() {
	sdk.SetDefaultLogger(nil)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := sdk.Serve(ctx, echo{}); err != nil {
		log.Fatal(err)
	}
}
```

Stdout belongs to the protocol. Write logs to stderr only. The daemon puts stderr in the stream log of the connector.

## Logs

The daemon stamps each stderr line with its own time. So a line in Trebi mode (`TREBI_STATE_DIR` set) has no time: `level=WARN msg=x k=1`. Outside Trebi, a line starts with the local time as `YYYY-MM-DD HH:mm:ss`: `2026-11-17 11:28:54 level=WARN msg=x k=1`.

`sdk.SetDefaultLogger(opts)` sets `slog.Default` to a handler with this format and returns the logger. Call it first in `main`, before a constructor reads `slog.Default`. `sdk.NewLogHandler(w, trebi, opts)` gives the same handler for another writer. `Serve` logs through `slog.Default` and writes one `serve started` line at each start. `WithLogger` replaces the logger.

## The reference sandbox

`sdktest.NewSandbox(cfg)` is the reference adapter that `trebi connector conformance` must pass. It has three rooms and one thread. `sdktest.SandboxConfig.Login` lists its login methods; a method with a `Reason` is not available. The type of a method sets its fake flow: `phone` shows two QR codes, `browser` a `url` step with a pasted fallback field, `existing` a pick list of two accounts that sets `accounts`, and `key` one secret field. It serves every write feature on its rooms. It emits a `message` event with `sender.self: true` for each send. It keeps its login, rooms, and events in `$TREBI_STATE_DIR/sandbox.json` with relative paths only, so a restart or a restore stays logged in. An unknown room gives `not_found`. A send with no text and no file gives `invalid`. It writes nothing outside the state and cache folders.

With `sdktest.SandboxConfig.Subscriptions`, it also has the features `subscriptions` and `webhooks`. It has one dynamic room field `target` with three options. `sandbox/alpha` and `sandbox/beta` use mode `api`: with a webhook, they become `active`, and each new one gets one POST to the webhook URL. The body is `{"target": …, "text": "hello"}` and the header `x-sandbox-signature` is `sha256=<hex HMAC of the body>` with the webhook secret. `sandbox/manual` uses mode `manual`: it becomes `action_required` and asks for a `code`. After `subscriptions/submit`, it becomes `active` and gets one delivery. Without a webhook, each target becomes `polling`. `webhook/receive` checks the signature and emits one `message` event in the room of the target.

Use it in SDK tests and as an example. A connector program does not use it for `serve --sandbox`: the sandbox of a program runs the real adapter of the program over a fake service, so the conformance check tests the program code. See `connectors/discord-cli/internal/fakediscord` and `connectors/whatsapp-cli/internal/wa/fakewa`.

## Tests

`sdktest` runs an adapter in-process from the daemon side:

- `sdktest.Run(t, adapter, "contract/flow.reply.jsonl")` plays a transcript. It sends each daemon line and checks that each adapter line matches, with `"<any>"` as a wildcard. It maps the request ids.
- `sdktest.Start(adapter)` returns a `Conn` with `Initialize`, `Call`, `Notify`, and `WaitNote` for single requests.
- `Conn.LogIn(method)` runs the login of `trebi connector conformance`: `auth/begin`, an answer to a first step with fields (`sdktest.Answer`: the default, else the first choice, else `sandbox`), and the wait for `auth/done`.

## Versions

`sdk/v0.16.0` adds the standard skill forms: the index, `<name>`, `<name>/<FILE>`, `--setup <dir>`, and `--export <dir>`. `Export` takes the skill name and writes `<dir>/<name>/`. See "Skills".

`sdk/v0.15.0` adds `Room.Members`, the people of a room in the form of `Author.ID`, without the account itself. It goes in the field `members`. Leave it empty when the adapter does not know the people. The daemon uses it to know who heard each message.

`sdk/v0.14.0` adds the package `sdk/skills`, the `<bin> skills` command. See "Skills".

`sdk/v0.13.0` adds `Room.ParentID`, the id of the parent of a room (for example the server of a Discord channel). It goes in the field `parent_id`.

`sdk/v0.10.0` moves the reference adapter to `sdktest`: use `sdktest.NewSandbox` and `sdktest.SandboxConfig`. It adds `ErrTrebiSets` and `ErrSetInTrebi`, the two errors of Trebi mode. `AsError`, `FeatureOf`, `LoginTypes`, `TimeLayout`, `SentFile`, and `StateFile` are no longer exported.

`sdk/v0.8.0` changes the login to login methods. `InitializeResult.Login` is removed. `Authenticator` gets `LoginMethods`, `BeginAuth` gets the method id in place of the step kind, and `SubmitAuth` gets `map[string]sdk.Value`. The SDK answers the new request `auth/methods`. `AuthBeginParams.Kind` is now `Method`. `StepField` gets `URL`, `Choices`, `Multiple`, and `Default`. `Status`, `AuthStatusResult`, and `AuthState` get `Accounts`. `SandboxConfig.Login` is a list of `LoginMethod`. Update the manifest `setup.login` to the object form at the same time, for example `- {id: qr, type: phone, label: Link your phone}`. It needs a `trebi` release with the same protocol.

`sdk/v0.7.0` adds `StateWatcher.Retain` and `WriteFileAtomic`. A change of a threshold now moves or recovers an open breach. The event ids of `StateWatcher` include an epoch, so the ids of an existing state file change once. A slow send now blocks only the sends of its room, and a send that waits for its room stops when its context ends. The first `status` no longer blocks the read loop.

`sdk/v0.6.0` adds `StateWatcher`, `NewStateWatcher`, `Above`, `Below`, `WithText`, the types `StateChange`, `Threshold`, and `EventEmitter`, and the event types `state.changed` and `state.recovered`. See "Watch a state".

`sdk/v0.5.0` adds `Status.Links` and the type `Link`. An adapter that serves its own pages sends them with `e.Status(sdk.Status{State: sdk.StateConnected, Links: []sdk.Link{{Label: "Open", URL: "http://127.0.0.1:7480/"}}})`. The connector panel in Trebi shows each link as a button. Trebi keeps only links to `127.0.0.1`, `localhost`, a Tailscale address, or a `*.ts.net` name. A status with no links keeps the last links, and an empty list clears them.

`sdk/v0.4.0` adds the subscriptions: `InitializeParams.Webhook`, the interfaces `Subscriber`, `SubscriptionSubmitter`, and `WebhookReceiver`, `EmitterFrom`, `WebhookRequest.VerifyHMAC`, and the sandbox option `Subscriptions`. `MaxLine` is now 4 MiB, the same as the daemon. The `Emitter` interface gets `SubscriptionsChanged`, so a test fake that implements `Emitter` must add it. After a tag, do step 3 of "The SDK" in `../README.md`.

## Contract fixtures

`contract/` holds the wire fixtures of the protocol, byte-identical to `trebi/internal/connectors/protocol/testdata/contract/`. Do not edit them here. Edit them in `trebi` first, then copy the folder. `TestVendoredContract` fails when a sibling `trebi` checkout has other bytes.
