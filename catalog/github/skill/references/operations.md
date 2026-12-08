---
description: The eight operations of the connection, their JSON input, and how to run them.
---

# Operations

The assistant and jobs can call these operations of the connection. Each one takes a JSON object and gives a JSON object. An error gives `{"error": "...", "status": <GitHub status>}`. Exit code 2 is a bad input, and exit code 1 is a GitHub error.

Trebi runs each operation as `github-op <name>` with JSON on stdin. In a run or a shell, `github-cli op <name>` is the same command. `github-cli op` with no name lists the operations.

```bash
echo '{"query":"repo:octo/app is:pr is:open review-requested:@me"}' | github-cli op search
echo '{"repository":"octo/app","number":42}' | github-cli op get
echo '{}' | github-cli op my_work
```

## Read

These three only read. They are on by default:

| Operation | What it does | Input |
|---|---|---|
| `search` | Find issues and pull requests with the GitHub search words. The most recently changed comes first. | `query` (required), `limit` (1 to 50, default 20) |
| `get` | Read one issue or pull request with its last comments. A pull request also has its branches, reviews, and checks. A long body is cut at 8 KiB and has `truncated: true`. | `repository`, `number` (both required), `comments` (0 to 50, default 10) |
| `my_work` | List `review_requested`, `assigned`, and `my_pull_requests`. Each of your pull requests has `checks` and `review_decision`. | `limit` (1 to 50 for each list, default 20) |

## Change

These five change data. Trebi asks the user before each call:

| Operation | What it does | Input |
|---|---|---|
| `comment` | Add a comment to an issue or a pull request. | `repository`, `number`, `body` (all required) |
| `create_issue` | Open an issue. | `repository`, `title` (required), `body`, `labels`, `assignees` |
| `review_pr` | Approve, ask for changes, or comment. | `repository`, `number`, `verdict` (`approve`, `request_changes`, or `comment`; all required), `body` (required for `request_changes` and `comment`) |
| `merge_pr` | Merge a pull request. | `repository`, `number` (required), `method` (`merge`, `squash`, or `rebase`; default `squash`), `delete_branch` (default false) |
| `rerun_workflow` | Run a workflow run again. | `repository`, `run_id` (required), `failed_only` (default true) |

`merge_pr` with `delete_branch` deletes only a branch of the same repository that is not its main branch. GitHub refuses an approval of your own pull request.
