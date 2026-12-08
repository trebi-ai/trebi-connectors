---
description: Log in with an API key, check the login, and find the files of the CLI.
---

# Setup

In Trebi, the connection gives `PLUSVIBE_API_KEY`. `PLUSVIBE_WORKSPACE` is optional.

## Auth

```bash
plusvibe-cli auth status                               # check the key
plusvibe-cli auth show                                 # show the config, with the key masked
```

<!-- standalone -->
```bash
plusvibe-cli auth login                                # asks for the values
plusvibe-cli auth login --api-key XXXX --workspace W   # no questions
plusvibe-cli auth logout                               # deletes the config file
```

Config file: `~/.cli-tools/plusvibe-cli/config.toml`, mode 0600. Fields: `base_url`, `api_key`, `default_workspace`.
<!-- /standalone -->

## Files

- API base: `https://api.plusvibe.ai`
<!-- standalone -->
- Build script: `plusvibe-cli/scripts/build.sh` writes `plusvibe-cli/build/plusvibe-cli`.
- Config file: `~/.cli-tools/plusvibe-cli/config.toml` (mode 0600).
- Client types: `internal/client/*.go`.
<!-- /standalone -->
