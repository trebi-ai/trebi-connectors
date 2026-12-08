---
description: Read and change the org, the users, the API tokens, the groups, and the roles.
---

# Org, users, and tokens

These commands change the access to Axiom. Ask the user before you change or delete a user, a token, a group, or a role.

```bash
axiom-cli orgs list
axiom-cli orgs get --id <org-id>
axiom-cli orgs update --id <org-id> --body @o.json

axiom-cli users list
axiom-cli users get --id <user-id>
axiom-cli users current                          # the user of the token; see below
axiom-cli users update-current --body @u.json
axiom-cli users update-role    --id <user-id> --body '{"role":"admin"}'
axiom-cli users remove         --id <user-id>

axiom-cli tokens list
axiom-cli tokens get        --id <token-id>
axiom-cli tokens create     --body @t.json
axiom-cli tokens regenerate --id <token-id> --body @r.json
axiom-cli tokens delete     --id <token-id>

axiom-cli groups list|get|create|update|delete [--id <id>] [--body @g.json]
axiom-cli roles  list|get|create|update|delete [--id <id>] [--body @r.json]
```

`users current` can fail with status 500 for a personal access token. Use `axiom-cli auth status` to see the token in place of it.

For the form of `--body`, read [ingest and request bodies](ingest.md).
