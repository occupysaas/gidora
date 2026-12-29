# A larger import from a real Jira Cloud site

Observed on 2026-12-28 on the maintainer's own free site, with made-up data and documented
operations only. One new company-managed Scrum project with 3,100 issues, 455 comments, 100 work
logs, 150 links, 6 sprints and 120 files. [How it was done](../../designs/j8-larger-import.md).

## Observed

| Request | What it did |
| --- | --- |
| About 1,450 requests to fill the project, one at a time | No status 429. One connection was reset. |
| `issue/bulk` | Takes 50 issues, also with parents, components and versions. |
| `sprint/{id}/issue` | Takes 50 issues. An issue that moves on from a closed sprint keeps both. |
| `user` | Refuses made-up addresses at `example.com` with 400. |
| `field` | Issues in an epic have the epic's key in the field of type `com.pyxis.greenhopper.jira:gh-epic-link`, besides `parent`. Epics get a color (`gh-epic-color`, `jsw-issue-color`) and a status (`gh-epic-status`) that nobody chose. |
| `changelog/bulkfetch` | An epic and a parent get a change for each child, named `child` or `subtask`. |
| `issue/{key}/watchers`, `issue/{key}/remotelink` | A little over 2 issues a second for both together. Everything else about 50 issues comes in under a second. |
| `issue/{key}/worklog` | `started`, `created` and `updated` look like those of issues: `2026-12-20T09:00:00.000+0000`, in the time zone of the account. |
| `serverInfo` | `serverTime` has the same form. |
| Sprint dates | End with `Z`. |
| `timetracking`, `timespent` | Without work there is no time spent: `{}` and null. |

## The import

| Step | Result |
| --- | --- |
| Check | 29 seconds |
| Issues with comments and history | Under a minute |
| Watchers, web links and files | About 23 minutes |
| Killed after 1,550 issues, and again after 50 files | Repeating the command continued both times. Nothing was missing or there twice. |
| Every field of every issue, read from both sides | The same. Only a file of 26 MiB stayed behind, as the report said. |
| Changes | Those of fields that Gidora takes over came with author and date. Those about children, sprints, links and work logs stayed behind, as known. |

## What changed in Gidora

- The page and the command show how far the watchers and web links are.
- The report no longer counts epic links and Jira's own colors as left behind.
- Work logs and `serverInfo` write times like Jira.

Gidora still gives issues without work a time spent of `0m`. Clients may read it, and an upgrade
takes nothing out of an answer.

## Not tried

More than one person, groups, security levels, and waiting because of status 429. Tests with a
made-up Jira cover them.
