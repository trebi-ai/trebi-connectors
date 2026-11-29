---
name: bitwarden-cli
description: >
  Use the items of a Bitwarden vault as secrets in Trebi, through rbw. Use it when the user wants to bind a Bitwarden item to a job, to list the items, or to add, change, or delete one.
  Triggers: "bitwarden", "rbw", "vault item", "bind a secret", "bitwarden folder", "unlock the vault", "add a secret to bitwarden".
---

# bitwarden-cli - Bitwarden as a secret source

`bitwarden-cli` reads and writes the items of the Bitwarden vault that `rbw` has open on this machine. `rbw` is the unofficial Bitwarden program. It keeps the vault open in its agent. Binary: `bitwarden-cli`.

## The login

The program uses the login of this machine: the default `rbw` login. Trebi has no master password. When the vault is locked, the source shows "Locked". Ask the user to unlock it from the source page in Trebi, or with `rbw unlock`. Do not try to unlock it yourself. Do not ask the user for the master password.

In Trebi, `--profile` fails with "Trebi sets this value". The commands `set`, `update`, and `delete` fail with "Set this value in Trebi": Trebi writes a value through its own approved path.

## Refs

A ref names one value of one item: `Folder/Item Name#field`.

- `Development/Github Fritz` is the password of the item "Github Fritz" in the folder "Development".
- `Development/Github Fritz#username` is its user name. The fields are `password` (the default), `username`, `notes`, `totp`, and the name of a custom field.
- A nested folder is part of the folder name: `Development/Infra/Db root` is the item "Db root" in the folder "Development/Infra".
- An item with no folder has only its name: `Loose item`.
- An item name has no `/`. A ref with no match goes into "missing". It is not an error.
- Two items with the same folder and name make an unclear ref. Trebi reports it as missing. Ask the user to rename one.

To bind a value, list the items first. A list item has a ref and never a value. Then give the ref to the binding. Never print a value.

## Commands

```
bitwarden-cli list [--query TEXT] [--folder NAME] [--limit N] [--cursor TOKEN]
bitwarden-cli get REF...
bitwarden-cli set NAME --folder FOLDER [--field password] --from-file -
bitwarden-cli update REF --from-file -
bitwarden-cli delete REF
bitwarden-cli serve
```

- `list` prints a page as JSON: `items`, `total`, and `next`. The user picks the folders that Trebi can reach.
- `set`, `update`: the value comes from a file, or from stdin with `-`. A value never goes on the command line.
- `rbw` changes only the password and the notes of an item. `update REF#notes` changes the notes.
- A password has one line.
