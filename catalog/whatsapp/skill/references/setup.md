---
description: Install, log in with a QR code, sync the local store, check the store, and find where the files are, outside Trebi.
standalone: true
---

# Set up whatsapp-cli

In Trebi, the connection does the login, the sync, and the store. Do this setup only when you use `whatsapp-cli` on its own.

## Install

- Trebi installs `whatsapp-cli` from the catalog into the connector folder.
- To build it, run `connectors/whatsapp-cli/scripts/build.sh` in `github.com/trebi-ai/trebi-connectors`. It writes `connectors/whatsapp-cli/build/whatsapp-cli`. The build needs CGO and the `sqlite_fts5` build tag.
- The program is a Go CLI that uses cobra. `whatsapp-cli --version` (or `-v`, or `whatsapp-cli version`) prints the version.

## Log in

Scan the QR code one time. The session stays for weeks. You scan again only after `auth logout` or when the phone removes the linked device.

```bash
whatsapp-cli auth
whatsapp-cli auth --follow
whatsapp-cli auth --idle-exit 30s
whatsapp-cli auth status
whatsapp-cli auth logout
```

- `auth` shows the QR code, then does the first sync. Scan the code in WhatsApp on the phone, in Linked devices.
- `--follow` continues the sync after the login. `--idle-exit` stops the first sync when no data comes for this time (default 30s). `--download-media` also downloads the media in the background.
- `auth logout` ends the session on WhatsApp.

## Sync the local store

The read commands read only the local store. The store gets new messages only while `sync` or `listen` runs.

```bash
whatsapp-cli sync --once --json --idle-exit 5s
whatsapp-cli sync --once --idle-exit 5s
whatsapp-cli sync --follow
whatsapp-cli sync --once --refresh-contacts --refresh-groups
whatsapp-cli sync --download-media
```

- `--once` syncs until no data comes for `--idle-exit` (default 30s), then stops. Use it in an agent: `sync --once --json --idle-exit 5s`.
- With no `--once`, `sync` continues until you stop it (`--follow` is the default).
- `--refresh-contacts` and `--refresh-groups` also copy the contacts and the joined groups into the local store. `--download-media` also downloads the media in the background.
- `--max-reconnect` is the time to try again after a disconnect (default 5m, `0` is no limit).
- `sync` never shows a QR code. With no login, it fails and tells you to run `whatsapp-cli auth`.

## Check the store

```bash
whatsapp-cli doctor
whatsapp-cli doctor --connect
```

`doctor` shows the store, the login, the lock, and the full-text search. `--connect` also tries a live connection; it needs the store lock.

## One process for each store

One process at a time holds the store lock (the `LOCK` file in the store). `sync`, `listen`, `auth`, and each command that goes online take it. The `send` commands and `media download` go to a running `listen` over a Unix socket, so you do not stop `listen` first. For the other commands, stop `sync` or `listen` first when `doctor` shows a lock conflict.

## Settings and env

- `--store DIR` sets the store folder. The order is `--store`, then `WHATSAPP_CLI_STORE_DIR`, then `~/.whatsapp-cli`.
- `WHATSAPP_CLI_DEVICE_LABEL` sets the name that the phone shows for this linked device. `WHATSAPP_CLI_DEVICE_PLATFORM` sets the platform type (for example `SAFARI`; an unknown value gives `CHROME`).
- In Trebi (`TREBI_STATE_DIR` is set), the CLI reads none of these. The store is `TREBI_STATE_DIR`, `--store` fails with "--store: Trebi sets this value", and the device name is the `WA_DEVICE_NAME` input.

## Where things live

- Store files: `session.db` (the whatsmeow session), `whatsapp-cli.db` (the messages and the search index), `media/`, `LOCK`, and the socket `whatsapp-cli.sock` while a process holds the connection.
- Source: `connectors/whatsapp-cli/` in `github.com/trebi-ai/trebi-connectors`. Module: `github.com/trebi-ai/trebi-connectors/connectors/whatsapp-cli`.
- Trebi channel: `whatsapp-cli serve` speaks `trebi-connector/1` on stdin and stdout. The Trebi daemon starts it. While it runs, the `send` commands go to it. `serve --sandbox` runs the same adapter over a fake WhatsApp for tests.
