---
name: infisical-cli
description: >
  Use the secrets of Infisical projects as secrets in Trebi, through the Infisical program of this machine. Use it when the user wants to bind an Infisical secret to a job, to list the secrets, or to add, change, or delete one.
  Triggers: "infisical", "infisical secret", "bind a secret", "infisical project", "infisical environment", "add a secret to infisical".
---

# infisical-cli - Infisical as a secret source

`infisical-cli` reads and writes the secrets of Infisical projects through the `infisical` program of this machine. Binary: `infisical-cli`.

## The login

The program uses the login of this machine: the login of the `infisical` program. When no login exists or the login ended, the source shows "Log in". Ask the user to run `infisical login` on this machine. Do not ask the user for a password or a token.

In Trebi, `--domain` and `--profile` fail with "Trebi sets this value". The commands `set`, `update`, and `delete` fail with "Set this value in Trebi": Trebi writes a value through its own approved path. The input "Infisical address" sets the server.

## Refs

A ref names one secret: `project/env/path/NAME`.

- `project` is the slug, the name, or the id of the project.
- `env` is the slug of the environment, for example `dev`.
- `path` is the folder in the project. Write `_` for the root. Write `app/db` for the folder `/app/db`.
- `NAME` is the name of the secret.
- Example: `ocral/dev/_/MAC_PASSWORD` is the secret `MAC_PASSWORD` in the root of the environment `dev` of the project `ocral`.
- A secret has one value and no fields. A ref with no match goes into "missing". It is not an error.

The folder of a secret is its ref without the name, for example `ocral/dev/_`. The user picks the folders that Trebi can reach. A folder also gives access to the folders below it, except `_`: it names the root only.

To bind a value, list the secrets first. A list item has a ref and never a value. Then give the ref to the binding. Never print a value.

## Find a secret

```
infisical-cli list --query PASSWORD
infisical-cli list --folder ocral/dev --limit 50
infisical-cli list --folder ocral/dev --cursor <next>
```

`list` prints a page as JSON: `items`, `total`, and `next`. A list item has a ref and never a value. `--folder` takes a prefix: `project`, `project/env`, or `project/env/path`. A page holds 25 secrets by default and 100 at most. To get the next page, give the `next` token to `--cursor`.

## Read a value

```
infisical-cli get ocral/dev/_/MAC_PASSWORD ocral/dev/_/MAC_USER
```

`get` prints the value of each ref, one on each line. It reads the refs of one folder with one call to Infisical. Read a value only when the task needs it, and never show it to the user.

## Add, change, or delete a secret

```
infisical-cli set MAC_PASSWORD --folder ocral/dev/_ --from-file -
infisical-cli update ocral/dev/_/MAC_PASSWORD --from-file new-password.txt
infisical-cli delete ocral/dev/_/MAC_PASSWORD
```

- The value comes from a file, or from stdin with `--from-file -`. A value never goes on the command line.
- `set` needs `--folder` and prints the ref of the new secret.
