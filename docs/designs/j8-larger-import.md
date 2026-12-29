# J8: A larger import from Jira

[Issue 350](https://github.com/occupysaas/gidora/issues/350) · [Import design](jira-import.md)

## Why

The only import from a real Jira had 66 issues. Pages, limits and interruptions
show up only with more.

## Decisions

**A project of its own, on the maintainer's site.** About 3,000 made-up issues in a new
company-managed Scrum project, next to the ones from [J6](j6-import-check-guide.md): epics,
sub-tasks, links, components, versions, comments, status changes, work logs, files and sprints. The
free plan has room for it.

**Fill it slowly, through documented operations.** Issues are created 50 at a time, and sprints
take 50 at a time. Everything else is one request for one thing. There is never more than one request at
once, and `Retry-After` is obeyed. So this is ordinary use and not a load test.

**A few issues are extreme, the rest are plain.** One issue has more comments, changes and work logs than
fit on one page. One file is above Gidora's limit. The others are like those of a small team.

**Interrupt it where it hurts.** Kill the import without warning while it saves issues and again while it
copies files, then repeat the command. Afterwards nothing may be missing or there twice.

**Compare every issue.** Read both sides through their public APIs and compare each field, as in J6.

**Several people only in the tests.** Jira sends invitations to real addresses and refuses made-up ones.
Nobody was invited for this.

**Still one request at a time.** Watchers and web links are slow because Jira has no operation for many
issues. More requests at once would be faster, but would use up the site's limit for the people who
work there. So the import shows how far it is instead.

[What was observed](../compat/observations/2026-12-28-larger-import.md).
