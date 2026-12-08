---
description: The event types of the connection, the two watch modes of a repository, and the data of each event.
---

# Events

The room of each event is the repository, for example `octo/app`. The thread of an issue, a pull request, or a discussion event is its number. `sender.id` is the GitHub login, `sender.bot` is true for a bot account, and `sender.self` is true for the account of the login. Every `data` has `repository`. Most also have `action`, `url`, and `author`. `raw` has the full GitHub payload when it is smaller than 64 KiB.

## Repository events

Watch a repository in the connection to get these events. Each watch has a mode:

- Live: Trebi adds a webhook to the repository, and GitHub sends each change at once. This mode needs Trebi Cloud and a login that is an admin of the repository and can add webhooks.
- Check every minute: Trebi reads the repository events every minute or more. This mode is for a repository that you can only read, a login that cannot add webhooks, or no Trebi Cloud. The watch shows why it uses this mode.

| Type | When | `data` also has |
|---|---|---|
| `push` | Commits pushed to a branch | `branch`, `ref`, `head`, `commits` |
| `pull_request` | A pull request opened, changed, or closed | `number`, `title`, `state`, `merged`, `draft`, `base`, `head` |
| `pull_request_review` | A review on a pull request | `number`, `title`, `state`, `body` |
| `pull_request_review_comment` | A comment on a line of a pull request | `number`, `title`, `body`, `path`, `line` |
| `issues` | An issue opened, changed, or closed | `number`, `title`, `state`, `labels` |
| `issue_comment` | A comment on an issue or a pull request | `number`, `title`, `body`, `is_pull_request` |
| `release` | A release published or changed | `tag`, `name`, `prerelease` |
| `workflow_run` | An Actions workflow run that starts or ends | `run_id`, `name`, `status`, `conclusion`, `branch` |
| `create` | A branch or a tag created | `ref`, `ref_type` |
| `delete` | A branch or a tag deleted | `ref`, `ref_type` |
| `check_suite` | Checks on a commit end, for example CI from another service | `suite_id`, `app`, `status`, `conclusion`, `branch`, `head`, `number` |
| `status` | A commit status from another service | `sha`, `state`, `context`, `description`, `branches` |
| `deployment_status` | A deployment that starts, succeeds, or fails | `deployment_id`, `environment`, `state`, `description`, `ref`, `sha` |
| `discussion` | A discussion opened, changed, or answered | `number`, `title`, `category`, `state`, `answer_url` |
| `discussion_comment` | A comment on a discussion | `number`, `title`, `category`, `body` |

`check_suite`, `status`, `deployment_status`, `discussion`, and `discussion_comment` come only in the live mode. A watch that checks every minute never sends them. In that mode, `workflow_run` comes from a check of the Actions runs.

A switch between the two modes can send one change two times with a different event id. A webhook event id is the GitHub delivery id, and a checked event id starts with `poll:`. A job that must act one time for each change can check the number and the `updated_at` in `raw`.

## Your activity

These events come from the GitHub notifications of the login, for all repositories. They need no watch. Trebi checks them every minute or more, as GitHub asks.

| Type | When |
|---|---|
| `review_requested` | Someone asks for your review on a pull request |
| `mention` | Someone mentions you or your team (`data.reason` is `mention` or `team_mention`) |
| `assigned` | Someone assigns an issue or a pull request to you |
| `ci_activity` | A workflow run that you started ends |
| `activity` | Other activity on a thread you follow (`data.reason` tells why) |

`data` has `reason`, `subject_type`, `title`, `url`, `number` (when the thread has one), `thread_id`, and `updated_at`. The sender is the author of the newest comment, or else the author of the issue or the pull request. Trebi does not mark the notifications as read.

A fine-grained token cannot read notifications. The connection then stays connected with the message "Your activity needs the GitHub login, not a fine-grained token.", and it sends no "your activity" events.
