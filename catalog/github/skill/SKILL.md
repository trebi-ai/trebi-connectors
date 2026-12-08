---
name: github-cli
description: >
  GitHub in Trebi: the gh command with the login of the connection, operations to find, read, comment on, review, and merge issues and pull requests, and events from watched repositories and from your own GitHub activity. Use when the user wants to do GitHub work in a job, read or change issues and pull requests, run a workflow again, or start work when something happens in a repository or needs them.
  Triggers: "github", "gh", "pull request", "review my PRs", "what needs me on github", "github issues", "watch a github repository", "when a pull request opens", "when CI fails", "when someone mentions me on github".
---

# GitHub in Trebi

The GitHub connector gives three things:

- `gh`, the official GitHub command, with the login of the connection. Use it for most work.
- Operations that the assistant can call: three that only read, and five that change data and need approval.
- Events: changes in the repositories that the connection watches, and "your activity" (review requests, mentions, assignments, and more).

Binaries: `gh` and `github-cli`. Source: `connectors/github-cli` in `github.com/trebi-ai/trebi-connectors`.

## Use gh first

In a run, `gh` is the gh of the connection. It always uses the login of the connection, not the personal gh login of the user, and it works for github.com only. Prompts, colors, and the pager are off. `git clone`, `git fetch`, and `git push` of a `https://github.com/...` remote also use the login of the connection.

Use `--json` with a field list for output that you parse, and `gh api` for each endpoint that has no gh command:

```bash
gh pr list -R octo/app --json number,title,author,reviewDecision,statusCheckRollup
gh pr view 42 -R octo/app --json title,body,files,reviews,comments
gh pr diff 42 -R octo/app
gh pr checks 42 -R octo/app
gh issue list -R octo/app --label bug --json number,title,assignees
gh run list -R octo/app --status failure --limit 5 --json databaseId,name,headBranch,url
gh run view 123456 -R octo/app --log-failed
gh search prs --review-requested=@me --state=open --json repository,number,title,url
gh api repos/octo/app/actions/runs/123456/jobs --jq '.jobs[] | {name, conclusion}'
gh repo clone octo/app
```

These commands change data. Do them only when the job or the user asks for that change:

- `gh pr merge`, `gh pr close`, `gh issue close`
- `gh release create`, `gh release delete`
- `gh repo delete`, `gh repo archive`
- `gh workflow run`
- `gh api -X POST`, `gh api -X PATCH`, `gh api -X PUT`, `gh api -X DELETE`, and `gh api` with `-f` or `-F` fields (these send a POST)

Trebi refuses these gh commands in a run, and gh stops with exit code 2:

- `gh auth login`, `gh auth logout`, `gh auth refresh`, `gh auth switch`, `gh auth setup-git`, `gh auth token`. The connection holds the login. `gh auth status` works.
- `gh extension install`, `gh extension upgrade`
- `gh codespace`

When the connection has no login, gh stops with exit code 4 and the message "GitHub is not logged in. Log in on the GitHub connection in Trebi." Tell the user to log in on the GitHub connection.

## Check the login and find repositories

`github-cli` shows the account of the login, the repositories, their recent events, and their webhooks. Put `--json` (or `-j`) before the command for JSON output.

```bash
github-cli whoami
github-cli repos list --limit 10
github-cli --json repos list
github-cli events list octo/app
github-cli hooks list octo/app
```

- `whoami` shows the account of the login, its name, and its scopes. Trebi runs it to test a pasted token.
- `repos list` lists the repositories of the account, newest push first, with the admin access. The default `--limit` is 30.
- `events list <owner/repo>` lists the recent events of a repository.
- `hooks list <owner/repo>` lists the webhooks of a repository. You must be an admin of it.

Run `github-cli skills commands` to see all commands, and add a command path to see its flags, for example `github-cli skills commands repos list`.

## Operations

The connection has eight operations: `search`, `get`, and `my_work` only read; `comment`, `create_issue`, `review_pr`, `merge_pr`, and `rerun_workflow` change data, and Trebi asks the user before each call. Each one takes a JSON object on stdin and gives a JSON object. For the inputs and the errors, read [operations](references/operations.md).

```bash
echo '{"query":"repo:octo/app is:pr is:open review-requested:@me"}' | github-cli op search
echo '{"repository":"octo/app","number":42}' | github-cli op get
echo '{}' | github-cli op my_work
```

## Login

The connection has three login methods:

1. "Use the GitHub login on this machine": Trebi asks gh on this machine for its token each time it needs one. It does not copy the token. When the user logs out of gh, the connection asks for a login again. Log out of the connection does not log out of gh.
2. "Sign in with GitHub": the user types a code on a GitHub page. Trebi keeps the token in the state folder of the connection. It asks for the scopes `repo`, `read:org`, and `admin:repo_hook`.
3. "Paste a token": the input "Personal access token" (`GITHUB_TOKEN`). Trebi tests it with `github-cli whoami`. A classic token needs the scopes `repo`, `read:org`, and `admin:repo_hook`. A fine-grained token also works, but it gives no "your activity" events.

The token input wins over the other two.

An organization can limit the access of OAuth apps. When a repository of an organization is missing or gives 404 after "Sign in with GitHub", the organization did not approve the Trebi app. The user can ask for access on GitHub (Settings, Applications, Authorized OAuth Apps, Trebi), and an owner approves it in the organization settings (Third-party access). Or use another login method.

<!-- standalone -->

On its own, outside Trebi, the order is: the `--token` flag, the `GITHUB_TOKEN` env, the `GH_TOKEN` env, then `~/.cli-tools/github-cli/config.json` (`{"token": "ghp_…"}`). Outside Trebi, `gh` of this connector is the normal gh with no change. In Trebi, the `--token` flag fails with "Trebi sets this value".

<!-- /standalone -->

## Events

The room of each event is the repository, for example `octo/app`. Watch a repository in the connection to get its events: `push`, `pull_request`, `pull_request_review`, `pull_request_review_comment`, `issues`, `issue_comment`, `release`, `workflow_run`, `create`, `delete`, `check_suite`, `status`, `deployment_status`, `discussion`, and `discussion_comment`.

"Your activity" events come for all repositories and need no watch: `review_requested`, `mention`, `assigned`, `ci_activity`, and `activity`.

For the watch modes and the data of each type, read [events](references/events.md).
