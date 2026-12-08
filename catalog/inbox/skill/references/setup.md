---
description: Log in through Cloudflare Access, find the cause of an auth fault, and find the files of the CLI.
---

# Setup

## Auth (Cloudflare Access)

Cloudflare Access protects the Worker. The CLI has two methods. The service token is the default, and shell scripts and agents must use it:

- **Service token** (`auth_method = "service_token"`): the CLI sends the `CF-Access-Client-Id` and `CF-Access-Client-Secret` headers. The Access app needs a **Service Auth** policy that includes the token. Without it, Access sends the request to the login page of the IdP.
- **`cloudflared`**: the CLI runs `cloudflared access token -app <base>` and sends the JWT.

In Trebi, the connection gives `INBOX_CLI_BASE_URL`, `CF_ACCESS_CLIENT_ID`, and `CF_ACCESS_CLIENT_SECRET`. `INBOX_CLI_MAILBOX` is optional.

<!-- standalone -->
To set up the CLI outside Trebi, run `inbox-cli auth login`. It asks for the base URL, the auth method, the credentials, and an optional default mailbox. Then run `inbox-cli auth status`. The output must start with `OK`.
<!-- /standalone -->

## Find the cause of an auth fault

- `302 — Cloudflare Access redirected to its login page`: the Access app has no Service Auth policy, or the client id or the secret of the token is wrong.
- `403 Invalid or expired Access token`: the `POLICY_AUD` or `TEAM_DOMAIN` secret of the Worker is wrong.
- `expected JSON but got text/html`: Access almost always stopped the request before it got to the Worker.

When you cannot find the cause, run the command with `--verbose` (or `INBOX_CLI_DEBUG=1`). The CLI then shows the request URL, the headers that it sends (with the secrets hidden), the response status, the response headers (`Content-Type`, `Cf-Ray`, `Location`, `Set-Cookie`), and a part of the body on an error.

<!-- standalone -->
## Files

- Build script: `inbox-cli/scripts/build.sh` writes `inbox-cli/build/inbox-cli`.
- Config file: `~/.cli-tools/inbox-cli/config.toml` (chmod 600).
- The Worker source of the API: `workers/index.ts`.
- The Go copies of the schemas: `internal/client/types.go`.
<!-- /standalone -->
