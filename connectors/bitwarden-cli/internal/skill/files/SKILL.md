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

## Find an item

```
bitwarden-cli list --query github
bitwarden-cli list --folder Development --limit 50
bitwarden-cli list --folder Development --cursor <next>
```

`list` prints a page as JSON: `items`, `total`, and `next`. A list item has a ref and never a value. `--folder` also finds the items in the folders below it. A page holds 25 items by default and 100 at most. To get the next page, give the `next` token to `--cursor`. In Trebi, the user picks the folders that Trebi can reach.

## Read a value

```
bitwarden-cli get "Development/Github Fritz#username"
```

`get` prints the value of each ref, one on each line. Read a value only when the task needs it, and never show it to the user.

## Add, change, or delete an item

```
bitwarden-cli set "Github Fritz" --folder Development --from-file -
bitwarden-cli update "Development/Github Fritz" --from-file new-password.txt
bitwarden-cli update "Development/Github Fritz#notes" --from-file -
bitwarden-cli delete "Development/Github Fritz"
```

- The value comes from a file, or from stdin with `--from-file -`. A value never goes on the command line.
- `set` prints the ref of the new item. `--field` selects the field to set; the default is `password`.
- `rbw` changes only the password and the notes of an item. `update REF#notes` changes the notes.
- A password has one line.
