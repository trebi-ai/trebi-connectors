---
description: Log in outside Trebi, add a key for each workspace, and change the saved settings.
standalone: true
---

# Set up plane-cli

Trebi and OverSire set the key and the address. Do this setup only when you use `plane-cli` on its own.

## Log in

1. In Plane, open Profile Settings, then Personal Access Tokens, and make a token.
2. Run `plane-cli auth login`. It asks for the key, the host, the default workspace, and the default project.
3. Run `plane-cli auth status` to make sure that the key works.

```
plane-cli auth login
plane-cli auth status
plane-cli auth logout
```

`auth login` saves the settings in `~/.cli-tools/plane-cli/config.toml` (mode 0600). `PLANE_CONFIG` changes the path of the config file. `auth logout` deletes the file.

## More workspaces

A key works only in the workspace that made it. To use a second workspace, save its key:

```
plane-cli auth workspace add acme
plane-cli auth workspace add acme --api-key -
plane-cli auth workspace list
plane-cli auth workspace remove acme
```

`auth workspace add` asks for the key with a hidden prompt. `--api-key -` reads the key from stdin. `--host` sets the address of a Plane server of your own. The CLI tests the key and saves nothing if the test fails. Then `-w acme` uses that key.

A 401 "credentials were not valid" with `-w <slug>` tells you that the key is not for that workspace. A wrong slug gives 404.

## Saved settings

```
plane-cli config show
plane-cli config path
plane-cli config set workspace acme
plane-cli config set project ENG
```

The keys are `workspace`, `project`, `host`, and `api_key`.

## Flags and env vars

| Flag | Env var | Meaning |
|---|---|---|
| `--api-key/-k` | `PLANE_API_KEY` | The key |
| `--host` | `PLANE_HOST` | The API address. The default is `https://api.plane.so`. Set it for a Plane server of your own. |
| `--workspace/-w` | `PLANE_WORKSPACE` | The workspace slug |
| `--project/-p` | `PLANE_PROJECT` | The project UUID or identifier |
| `--verbose/-V` | `PLANE_DEBUG` | Print the HTTP details to stderr. `PLANE_DUMP_BODY=1` also prints the bodies. |

The order of precedence is: flag, env var, the `[workspaces.<slug>]` entry of the config file, then the top-level value of the config file.

## When an app sets the values

In a Trebi connection (`TREBI_STATE_DIR` is set), Trebi sets `PLANE_API_KEY` and `PLANE_HOST`. The CLI reads no config file: it does not read `~/.cli-tools/plane-cli` and `PLANE_CONFIG`. `--api-key` and `--host` fail with "Trebi sets this value". `auth login`, `auth logout`, `auth workspace add`, `auth workspace remove`, and `config set` fail with "Set this value in Trebi". The default workspace is the first workspace of `PLANE_PROJECTS`. Use `-w <slug>` for another one.

In managed mode, `PLANE_MANAGED_BY=OverSire` is set, and OverSire sets `PLANE_API_KEY`, `PLANE_HOST`, `PLANE_WORKSPACE`, and `PLANE_PROJECT`. The CLI reads no config file. `--api-key` and `--host` fail with "OverSire sets this value". `auth login`, `auth logout`, `auth workspace add`, `auth workspace remove`, and `config set` fail with "Set this value in OverSire". `listen` and `serve` fail with "OverSire does not run listen" and "OverSire does not run serve". `-w` and `-p` still work. The host app can refuse them.
