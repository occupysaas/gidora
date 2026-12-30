# Clients

What works with real, unmodified API clients. CI runs
[compat/jira-cli.sh](../../compat/jira-cli.sh) on every change to the server.

## jira-cli 1.7.0

[jira-cli](https://github.com/ankitpokhrel/jira-cli) (MIT). Configure it as a
`cloud` installation, with your email address and an API token from Gidora in
`JIRA_API_TOKEN`.

| Commands | Status |
| --- | --- |
| `init`, `me`, `serverinfo`, `project list`, `board list` | Work |
| `issue list`, with filters by type, status, priority, label, person, date, text or JQL, and as plain text, CSV or JSON | Works |
| `issue view`, `create`, `edit`, `assign`, `move`, `delete`, `comment add` | Work |
| Formatted text in `create`, `edit` and `comment add` | Differs: paragraphs and line breaks are kept, other markup such as `*bold*` shows as typed |
| `issue assign` and people filters by email address | Differs: only your own address, unless you are an administrator. Names always work |
| `issue comment add --internal` | Refused. Gidora can limit a comment to a role or group, but has no internal comments |
| `issue move` with `--comment` | Works for people who can comment |
| `issue move` with `--resolution` | Works if the move ends in a finished status and its screen has Resolution. Otherwise refused, so that nothing is lost |
| `issue view --comments` | Works |
| `issue list --created today`, also `week`, `month`, `year` and `--updated` | Work |
| `issue list --watching` and `--history` | Missing |
| `issue link`, `unlink` | Work |
| `issue clone` | Copies the issue, then fails to link the copy, unless an administrator adds a kind of link named `Cloners` |
| `issue watch`, `issue worklog add` | Work |
| `sprint list`, `add`, `close` | Work |
| `epic create`, `add`, `remove` | Work |
| `epic list` | Works; `epic list EPIC-KEY` is missing, as it uses the deprecated `getIssuesForEpic` operation |
| `release` | Missing |

`open` and the screens that ask questions aren't tested.
