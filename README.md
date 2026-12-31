# trebi-connectors

Connectors for [Trebi](https://github.com/trebi-ai/trebi) that live outside the daemon. This repository holds the public catalog, the Go SDK for the `trebi-connector/1` protocol, and the source of the CLIs that Trebi builds. `AGENTS.md` has the rules for an entry and the adapter folder contract. `.claude/skills/connector-authoring/SKILL.md` has the steps to build a connector program. `CONTRIBUTING.md` tells how to open a pull request for a new connector.

## Layout

| Folder | What it is |
|---|---|
| `catalog/` | One folder per connector: `trebi-connector.yaml`, `skill/SKILL.md` and optional `skill/references/*.md`, and event schemas. Trebi writes and reviews every entry. |
| `templates/` | One folder per agent template: `trebi-template.yaml`, `TEMPLATE.md`, optional `MEMORY.md`, `jobs/`, and `skills/`. Trebi reviews each entry. The official Trebi templates are here. |
| `schema/` | The manifest JSON Schema. It is vendored byte-identical from `trebi/internal/connectors/manifest/schema.json`. Do not edit it here. `trebi-template.schema.json` is the schema of a template bundle, vendored from `trebi/internal/templates/`. |
| `sdk/` | The Go SDK for `trebi-connector/1` (module `github.com/trebi-ai/trebi-connectors/sdk`). See `sdk/README.md`. |
| `connectors/` | The source of the programs that the catalog builds and hosts: `whatsapp-cli`, `discord-cli`, `github-cli`, `linear-cli`, `notion-cli`, `microsoft-todo-cli`, `mailbox`, `web-cli`, `host-cli`, `axiom-cli`, `slack-cli`, `vnc-cli`, `plane-cli`, `bitwarden-cli`, `infisical-cli`, and `browser-cli`. Each is a normal CLI plus a `serve` command that speaks the protocol; `browser-cli` has operations only, so it has no `serve`. See `connectors/README.md`. |
| `tools/catalogctl/` | Validates the entries, builds the snapshots, and writes and signs `index.json`. |
| `scripts/` | `validate.sh` checks the catalog. `publish.sh` uploads the catalog to R2. |

## Add or change a catalog entry

1. Add or edit `catalog/<name>/trebi-connector.yaml`. The folder name is the `name` field.
2. Put the skill in `catalog/<name>/skill/`: `SKILL.md` and optional `references/*.md`. `skill/` is the only copy that you edit. The guide `name` equals `install.bin`. The pointer from `<bin> skills --setup <dir>` must agree with `skill/`: the same name, the same description, and the same topics. A program keeps a byte-identical copy of the whole folder in `connectors/<cli>/internal/skill/files/`. `go generate ./internal/skill` makes it, and `scripts/validate.sh` fails when it is missing or differs.
3. Bump `version` for each change. A published version is immutable.
4. Run `scripts/validate.sh`. Add `--conformance` to run `trebi connector conformance --manifest catalog/<name>` on each entry. It needs a `trebi` with that command on `PATH`.

## Add or change a template entry

1. Add or edit `templates/<name>/`. The folder name is the template name. It holds `trebi-template.yaml` (`version`, `publisher`, `featured`), `TEMPLATE.md`, an optional `MEMORY.md`, `jobs/<job>/JOB.md` with the report folder that its `report:` key names, and `skills/<skill>/**`.
2. Use only the tags `home`, `work`, `developer`, and `marketing`. Name only connectors that are in `catalog/`, or `email`.
3. Bump `version` for each change. A published version is immutable.
4. Run `scripts/validate.sh --lint --template <name>`. It checks the entry, builds the bundle, and runs `trebi template lint` on the bundle and on the folder. It needs a `trebi` with `template lint` on `PATH`.

`catalogctl template-validate`, `template-bundle`, `template-build`, and `template-entries` do the work. `template-bundle --out DIR` needs no signing key.

## Add from a link

A connector does not have to be in the catalog. Any GitHub folder with a `trebi-connector.yaml` can install from a link. Trebi does not review it, and the user agrees to run it before the install.

1. Put `trebi-connector.yaml` in the folder of the tool. For a Go program, set `install.build: {go: .}` and `install.bin: <program>`. The folder (or a parent in the download) needs a `go.mod`, and the user needs Go on the computer.
2. Commit and push the folder.
3. Run `trebi connector check-link https://github.com/<owner>/<repo>/tree/<ref>/<path>`. Fix each row that fails, push, and check again.
4. Install with `trebi connector add <link>`, or with "From a link" on the New connector page.

A link with a branch follows the branch: Trebi checks for a new commit once a day. A link with a 40-character commit never changes. A private repository works when the GitHub login of the user can read it. `trebi guide connectors-and-rules` has the full manifest example and the list of checks.

## Publish flow

- A PR or a push that changes `templates/` runs the job `templates`. It picks the changed entries (each entry when `schema/`, `tools/catalogctl/`, the scripts, or the workflow change), downloads the newest `trebi` release, and runs `scripts/validate.sh --lint --template <name>`. The job `publish` needs it.
- A PR that changes `catalog/` or `schema/` runs `.github/workflows/catalog.yml`. It validates every entry. It downloads the newest `trebi` release, checks it against `SHA256SUMS`, and runs the conformance check on each entry that the PR changes. A change in an entry or in its program checks that entry. A change in `schema/`, `tools/catalogctl/`, the scripts, or the workflow checks each entry.
- A change in `sdk/` or `connectors/` runs `.github/workflows/sdk.yml`. It tests the SDK and each CLI that the change touches. A change in `sdk/`, `go.work`, or the workflow tests the SDK and every CLI. `scripts/changed.sh` lists the changed files for both workflows.
- A push to `main` runs the same workflow and publishes to the R2 bucket `trebi-catalog`, served at `https://catalog.trebi.ai/v1/`. The job runs in the environment `catalog-publish`.
- The layout in the bucket is `v1/index.json`, `v1/index.json.sig`, `v1/snapshots/<name>/<version>.tar.gz`, `v1/bin/<name>/<version>/<bin>_<os>_<arch>.tar.gz`, and `v1/icons/<name>.svg`.
- The template files are `v1/templates/index.json`, `v1/templates/index.json.sig`, and `v1/templates/snapshots/<name>/<version>.tar.gz`. The index has `format: "trebi-template-index/1"`. The same key signs it. A snapshot is a `trebi-template/1` bundle. `publish.sh` never writes a template snapshot key again, and `v1/index.json` does not change.
- Each index entry has `runs`. The value is `online` for an entry with an `actions.mcp.url` and no install and no events, for example `granola`. Other entries have `local`. `login` is the label of the first login method, so the UI can show "Log in with Granola" before the install.
- The index lists the entries that have a folder in `catalog/`. An entry with no folder leaves the index. Its snapshots stay in the bucket.
- A snapshot is a deterministic tar.gz of the entry folder. `publish.sh` never writes a snapshot key again. If the key exists with other bytes, the run fails.
- The signature is ed25519 over the bytes of `index.json`, in base64. The daemon embeds the public key.

## Programs from `connectors/`

An entry with `install: {catalog: true, bin: <cli>}` gets its program from the catalog. The source is `connectors/<cli>/`, and `connectors/<cli>/scripts/build.sh [version] [output]` builds it for the host platform.

1. Change the code in `connectors/<cli>/` and bump `version` in `catalog/<name>/trebi-connector.yaml` in the same PR.
2. On `main`, the `plan` job of `catalog.yml` lists each `install.catalog` entry whose version is not in the published index.
3. The `build` job runs once for each platform that has pending builds, and builds all pending programs of that platform. It tries the artifact upload a second time when the first one fails. It stamps the entry version into the program. The archive holds each file that `build.sh` writes in the output folder, so a helper program such as `slack-op` or `plane-op` ships next to the program.
4. The `publish` job puts the archives in `v1/bin/`, and the index lists the digest of each archive. The daemon checks that digest before it installs the program.

There are no release tags and no GitHub releases for these programs. A published archive is immutable, like a snapshot.

A developer can also use `go install`. The program then shows the module version, not the entry version.

```bash
go install github.com/trebi-ai/trebi-connectors/connectors/discord-cli@latest
go install github.com/trebi-ai/trebi-connectors/connectors/github-cli@latest
CGO_ENABLED=1 go install -tags sqlite_fts5 github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli/cmd/whatsapp-cli@latest
```

## The SDK

The CLIs in `connectors/` require the SDK by its tag `sdk/vX.Y.Z`. The committed `go.work` builds them against the SDK in the same commit, so a PR can change the SDK and a CLI together. To release an SDK change:

1. Merge the SDK change.
2. Push the git tag `sdk/vX.Y.Z` on that commit. There is no GitHub release.
3. Bump the SDK require in `connectors/*/go.mod` and the version of the `replace` in `go.work`.

## Build and test

```bash
(cd sdk && go test ./...)
(cd connectors/discord-cli && go test ./...)
(cd connectors/whatsapp-cli && CGO_ENABLED=1 go test -tags sqlite_fts5 ./...)
for c in github-cli linear-cli notion-cli microsoft-todo-cli mailbox web-cli host-cli axiom-cli slack-cli plane-cli bitwarden-cli infisical-cli browser-cli; do (cd connectors/$c && go test ./...); done
(cd tools/catalogctl && GOWORK=off go test ./...)
scripts/validate.sh --skills
scripts/validate.sh --conformance
```

## License

The repository is under the MIT license in `LICENSE`. This includes the SDK and each catalog entry. `connectors/whatsapp-cli` also keeps its upstream MIT `LICENSE`.
