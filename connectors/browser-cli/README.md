# browser-cli

A small Go CLI that runs a script on a page in a Chromium browser of this machine. The page opens in a new tab with the logins of that browser, and the tab closes at the end. It starts no AI. The catalog entry `catalog/browser` uses it for its operation `run_script`. The skill is `catalog/browser/skill/SKILL.md`. `browser-cli skills` prints it with the command reference, and needs no network.

## Build

```bash
go build -o browser-cli .
./scripts/build.sh            # writes ./build/browser-cli with version metadata
```

## Use on its own

Start a browser with an open debugging address, and log in to your sites in its window. Chrome 136 and later opens the address only for a profile folder that is not the default one:

```bash
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --remote-debugging-port=9222 --user-data-dir="$HOME/.browser-cli-profile"
```

Each program on this machine can use the logins of this browser while its address is open.

`browser-cli run` reads one JSON object from stdin and prints one JSON object:

```bash
echo '{"url": "https://shop.example.com/orders", "script": "return document.title"}' | browser-cli run
```

| Name | What it is |
|---|---|
| `url` | The page to open. |
| `script` | The body of an async function that runs in the page. It gets `values` and `loginNeeded(message?)`. |
| `values` | Texts, numbers, and booleans for the script. |
| `BROWSER_ADDRESS` (env) | The debugging address of the browser. The default is `127.0.0.1:9222`. The program accepts a loopback address only. |

A list gives `{"items", "count"}`, an object stays as it is, another value gives `{"value"}`, and no result gives `{}`.

## Use with Trebi

Trebi runs `browser-cli run` for the operation `run_script`. The program has no `serve` command, no events, and no state.

- Exit code 77: the script called `loginNeeded()`. Stderr holds the text for the person. Trebi ends the step with "Login needed", gives it no other try, and wakes no agent.
- Exit code 76: the script started, but its end is not known. The page changed, the tab or the browser closed, a signal came, or the result is not JSON. Trebi does not run the script again, because it can have done its work.
- Exit code 1: each other error, with its text on stderr: a fault before the script started, or an error that the script threw. A step with `retry` runs again.
- SIGTERM and SIGINT: the program closes its tab and ends. Trebi sends SIGTERM when the 120 seconds of the operation are over.

`internal/browser` speaks the Chrome DevTools Protocol. The values of a script go in as an argument of a function call, never as a part of the code. The tests use a fake DevTools server, so no test needs a browser. The fake does not run JavaScript: after a change of the wrapper in `internal/browser/run.go`, run the program one time on a real browser with a new profile.

The rules for all connector programs are in "Adapter folder contract" in `../../AGENTS.md`.
