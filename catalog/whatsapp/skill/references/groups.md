---
description: Get the data of a group, rename it, add and remove members, make and revoke invite links, join, and leave.
---

# Manage WhatsApp groups

`groups list` reads the local store. Each other `groups` command goes online and saves the result in the local store. A group JID ends in `@g.us`.

```bash
whatsapp-cli groups list --query "Project"
whatsapp-cli groups refresh
whatsapp-cli groups info --jid "123@g.us"
whatsapp-cli groups rename --jid "123@g.us" --name "New Name"
```

`groups refresh` gets all groups that you are in. `groups info` gets one group.

## Members

`--user` is a phone number or a JID. It is repeatable.

```bash
whatsapp-cli groups participants add --jid "123@g.us" --user 15551234567
whatsapp-cli groups participants remove --jid "123@g.us" --user <JID>
whatsapp-cli groups participants promote --jid "123@g.us" --user <JID>
whatsapp-cli groups participants demote --jid "123@g.us" --user <JID>
```

## Invite links, join, and leave

```bash
whatsapp-cli groups invite link get --jid "123@g.us"
whatsapp-cli groups invite link revoke --jid "123@g.us"
whatsapp-cli groups join --code <INVITE_CODE>
whatsapp-cli groups leave --jid "123@g.us"
```

`invite link revoke` resets the link and prints the new link. The old link stops working. `join --code` takes the code from the end of an invite link.

## The connection

The commands that go online need the WhatsApp connection of the store for themselves. They do not go through `serve` or `listen`. While one of these runs, they fail with "store is locked". In Trebi, this is the case while the channel runs.
