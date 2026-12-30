# A28: More commands of jira-cli

Issue: [#349](https://github.com/occupysaas/gidora/issues/349), part of [After 1.0.0](../paths/README.md#after-100)

## Decisions

### Version 2 operations

jira-cli asks under `/rest/api/2/` for two operations that Gidora did not
answer: reading an issue (`GET /rest/api/2/issue/{issueIdOrKey}`) when it
unlinks two issues, and adding a worklog
(`POST /rest/api/2/issue/{issueIdOrKey}/worklog`). Both run their version 3
operation, as the other version 2 operations do. Version 2 answers keep the
version 3 format, so rich text in them is a document. An empty `parent` and
the mark of a public comment stay ignored. A worklog's plain-text `comment`
becomes rich text, and an empty one becomes null.

### Comments in an issue

`GET /rest/api/3/issue/{issueIdOrKey}` includes `fields.comment` when the
request names it or asks for `*all`. It holds every comment the reader can
see, oldest first, in the shape of `getComments`: `startAt` is 0 and
`maxResults` and `total` are the number of comments. A hidden comment is left
out of the list and the counts.

### Date functions in JQL

`startOfDay()`, `startOfWeek()`, `startOfMonth()` and `startOfYear()` work on
`created`, `updated`, `duedate`, `worklogDate` and custom date fields, with
`=`, `!=`, `<`, `<=`, `>` and `>=`. They take no arguments yet. Gidora has no
time zone setting, so they use UTC. A week starts on Monday, as Jira does when
its dates use ISO 8601. Other Jira date functions and increments stay refused.

### Other commands

`issue watch` uses operations that Gidora already answers. `epic list`,
`epic add`, `epic remove`, `sprint add` and `sprint close` also work.
`epic list EPIC-KEY` does not: it calls the deprecated
`GET /rest/agile/1.0/epic/{epicIdOrKey}/issue` operation, which Gidora leaves
out like other deprecated operations. It is listed as missing in
[Clients](../compat/clients.md).

## Checks

`compat/jira-cli.sh` runs `issue watch`, `issue worklog add`, `issue unlink`,
`issue view --comments`, the date words of `issue list`, `epic list`,
`epic add`, `epic remove`, `sprint add` and `sprint close`. It checks the
result through Gidora's API.
