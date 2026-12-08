---
description: Check spintax and the text of an email on this machine, with no API call and no API key.
---

# Validate spintax and email text

`validate` runs fully on this machine. It needs no API call, no workspace, and no credentials.

```bash
plusvibe-cli validate spintax "{{random|Hi|Hello}}"     # text as an argument
plusvibe-cli validate spintax --file body.md            # text from a file
plusvibe-cli validate spintax -t "{{first_name}}"       # text with the --text flag
plusvibe-cli validate email --subject "Hi {{first_name}}" --file body.md
plusvibe-cli -j validate spintax "{{random}}"           # JSON output
```

- Give the input in exactly one way: `--file`, `--text` (`-t`), or an argument.
- The CLI shows all errors as a list, not only the first. It shows the warnings in a separate list.
- The exit code is not zero **only when there are errors**. A warning never fails.
- `-o json` gives `{valid, errors[], warnings[]}`. Each issue has `severity`, `message`, `line`, `column`, and `snippet`.

## Spintax dialect

PlusVibe uses double braces: `{{random|a|b}}`, `{{fallback|{{first_name}}|Sir}}`, `{{merge_tag}}`. One `random` or `fallback` section can hold only one merge tag. An empty option (`{{random||Hello}}`) is valid by design.
