# Known gaps

What Gidora doesn't do yet. The [roadmap](paths/README.md#after-100) shows what is planned and
what you can work on. Missing from this list? That is worth
[reporting](https://github.com/occupysaas/gidora/issues/new?template=interface-feedback.yml).
Report a security problem as [SECURITY.md](../SECURITY.md) describes.

English, German, French, Brazilian Portuguese and Hebrew are always complete. The other languages can fall behind when the interface changes, and then show English for new messages.

## In the web app

- [Bulk changes](designs/a14-bulk-changes.md) edit one field at a time and leave out
  time estimates. The first
  selected issue supplies the choices. A different screen or project can refuse
  the value. Status changes need a common transition and cannot fill in a form.
  There is no undo. The mock finishes jobs immediately.

- [Moving issues](designs/a29-move-issues.md) to another project tells no webhooks. Values of
  custom fields that the new project doesn't have are kept, but not shown there.

- [Search to choose](designs/u2-search-to-choose.md) finds people by a former name in the
  administration log only if the whole name is typed. Groups, projects and filters show the
  first 20 matches at most.
- [Email addresses](designs/d1-lowercase-emails.md) lose their original capitals.
  Gidora cannot distinguish mailboxes that differ only in case.
- [Single sign-on](single-sign-on.md) takes groups from one provider only. Without
  [SCIM](single-sign-on.md#let-the-provider-manage-accounts), changes there arrive when
  someone signs in again, and nobody is deactivated. SCIM is only
  [tested with authentik](single-sign-on.md#authentik), has no groups inside groups, and can't give the address of a deleted person to
  a new one. Gidora doesn't notice when someone [signs out](designs/l8-provider-groups-signout.md)
  at the provider only. Nobody is told by email about a new link to their account. An older invitation
  may show the removal button before a password was set. Ask an administrator
  for a password link first.
- [Sprint reports](designs/r2-sprint-reports.md) leave out deleted issues, and every day counts, weekends too.
  For sprints that were started before this version or imported, they use the start date.
  The report of an active sprint lists no issues. After an import, its numbers can differ from those on the page of closed
  sprints. No native reader has looked at the chart in Hebrew yet.
- [Sprints](designs/b4-sprints.md): a board shows
  all its issues again once every sprint is deleted. [Sprint](designs/b6-sprint-field.md)
  is outside screen settings and Edit all.
- [Estimates](designs/b7-estimates.md) are added up on the board, the backlog and in the
  reports of sprints, not in searches. A project administrator has to choose the number field,
  also after an import from Jira. On the backlog only people who can edit every issue of
  the project get the button to change one.
- [Pictures](designs/a16-project-details.md) for projects, issue types and priorities
  are cut from the top left of an upload: the web app can't move or resize the square,
  only the API can (`x`, `y` and `size`). Each can have 20 uploads. People choose from
  the [drawings](designs/a27-peoples-pictures.md) only and can't upload a picture of their
  own. For someone who hasn't chosen, the web app shows the first letter of the name, and programs
  that use the API get the first drawing. Gidora has one project type, `software`.
- [Attachments](designs/w4-attachments.md) have previews only of PNG, JPEG and GIF
  pictures up to about 50 megapixels. Server administrators can
  [limit the files of each project](designs/w8-file-storage.md). Nothing limits the
  files of one person or of the whole server.
  [Search](designs/w7-search-files.md) checks whether an issue
  has files. It cannot match file names, types or contents.
- [Notifications](designs/n3-notification-list.md) cover what the project's
  [scheme](designs/a21-notification-schemes.md) names, mentions, and messages from people and rules.
  Schemes have no events for links, attachments, sprints and deleted issues or entries, and can't
  name the lead of a component or a group field. The default for new projects can't be changed.
  People [choose](designs/n6-notification-settings.md) which of these reach them in the app and by
  [email](email.md), in general and for single projects. [Emails](designs/n7-quiet-notifications.md)
  can come once a day and pause in quiet hours, which are the same on each chosen day. If Gidora
  doesn't run for a day, it drops the emails that were due. The time zone someone chooses only
  counts for emails and alerts, and is suggested for new rules on a schedule.
- [Alerts on devices](designs/n9-live-notifications.md) don't work on phones that allow
  them only for installed apps, or if the server reaches the internet through a proxy. One
  that is already on a screen stays there when the notification is read elsewhere. An open
  page can take ten minutes to notice a change of a group's role in a project, of a permission
  scheme, a security level or administrator rights. Boards and issues don't update by themselves.
- [Issue security](designs/p7-issue-security.md) leaves gaps in issue numbers.
  It covers whole issues. Fields have no separate restrictions.
- [Comments for a role or group](designs/p11-private-comments.md) don't change the
  issue's update time, so programs that ask for recent changes miss them. The
  list of people and groups to mention doesn't say who can't read the comment, and it
  counts a group's members who can see the issue, not those who can read the comment. Files
  belong to the issue, even if only a limited comment refers to them.
- [Permission schemes](designs/p9-scheme-choices.md) support people fields.
  There are no group fields. Security levels cannot use field values.
- [People searches](designs/a23-people-operations.md) by structured query cover reporters and assignees
  of a project. There are no default role members for future projects. Personal search columns stay in the browser.
- Each person and [group](designs/p5-groups.md) has one role per project.
- Administrators can manage other people's watches only through the API.
- [Time tracking](designs/a9-time-tracking.md) uses five eight-hour days per week. Issues without work have a
  time spent of `0m`, which Jira leaves out. The remaining
  estimate is shared even when the work entry is private. Sprint reports leave
  worklogs out. There are no worklog properties, alternative providers or bulk moves and deletes.
- [Votes](designs/a12-issue-likes.md) are always enabled and frozen while an issue is resolved.
- An administrator has to send the links for new accounts. People can ask for a link when they
  [forgot their password](designs/l9-forgotten-password.md), but only with a mail server. Nobody
  is told by email that their password was changed.
- The [workflow editor](designs/s3-workflow-editor.md) saves shared status edits
  separately after the graph. When two people change the same thing, the second one
  [has to reload](designs/s6-workflow-names.md) and enter their changes again, or can keep
  them as a [draft](designs/s10-workflow-diagram.md).
- An import from Jira that hasn't finished can't be resumed after someone changes the
  statuses or moves of its workflow.
- [Boards](designs/s12-several-boards.md) show one project. All boards of a project share its
  sprints and backlog, and completing a sprint also counts issues that a board's filter
  hides. The page of an issue links to the first board, even if its filter leaves the issue out.
  Only saved columns can have [limits](designs/s11-column-limits.md).
- [Custom fields](designs/f8-field-contexts.md) have one default value for each group of
  projects, and none for people. The API can replace a choice on up to 100 live issues at once.
  [Shared field lists](designs/a20-field-schemes.md) are managed through the API.
  They use general choices and defaults. Projects with local contexts keep their own settings.
  System fields are fixed.
  Unless you choose [columns](designs/f9-search-columns.md),
  search results show the first five custom fields used in JQL.
- [Epics and sub-tasks](designs/a6-epics-subtasks.md) have three fixed levels, and a parent is in
  the same project. The Jira import leaves other parents out. Epics have no colors, no page with their
  progress and no order of their own. Sub-tasks can't be ranked by themselves.
- [Components](designs/a7-components.md) belong to one project. The simple search doesn't offer them,
  results can't be sorted by them, and an action of a move can't set them. The import from Jira brings
  neither their leads nor components without issues.
- [Versions](designs/a8-versions.md) belong to one project. There are no reports about them, no release notes,
  no links to related work, and nobody is responsible for one. The simple search doesn't offer them, results
  can't be sorted by them, JQL can't compare them with `<` or `>`, and an action of a move can't set them.
  Webhooks and notifications don't tell when a version is released, merged or deleted, or which
  issues that changed. The import from Jira brings neither their start dates nor versions without issues.
- [Web links](designs/a11-web-links.md) show the title and host only. The app does not load previews or icons.
- [Links between issues](designs/a4-issue-links.md) can't be added while creating an issue in the
  web app, and webhooks have no events of their own for them.
  A link to another project, or to an issue with a security level, doesn't change when an issue was
  updated. Moves don't check whether an issue is blocked. JQL has `linkedIssues()` but no
  `issueLinkType`.
- [Reports over time](designs/r3-progress-reports.md) go back 400 days at most, and velocity shows the last ten closed
  sprints. Velocity is that of a project, whatever the filter of a board. The report of a filter counts the issues that it finds today, not those
  that it would have found then. Nothing lists the issues behind a number.
- [Reports on dashboards](designs/r6-report-gadgets.md) cover the whole project or sprint even on filtered boards.
  An imported status without an ID can only be chosen on the full page. Refresh by hand or return to the tab
  after at least five minutes. Move gadgets through their menu.
  The color that the API can give a gadget isn't shown.
- [Quick filters](designs/a25-board-operations.md) are defined by project administrators. The address keeps each reader's choice.
  Only boards created from saved filters since this change know their source. With [more than 1,000 issues](designs/p13-large-projects.md) a board
  shows the first 100 of each column and more on demand. "Bottom" is then only offered
  when a column is loaded to its end. For people who can't change the order, a card that they
  move may appear in another place of the new column for some seconds.
- [Changes by other people](designs/b8-live-boards.md) appear by themselves on boards, backlogs and issues, but not
  in search, dashboards and reports.
- [Pictures in texts](designs/w5-pictures.md) can't be resized or aligned, and captions
  aren't shown. A new issue can only get them after it is created. Everyone who can see
  the issue finds them among its files, also those from a limited comment or from a text
  that was never saved.
- [Tables](designs/w9-tables.md) in texts can't merge or split cells, and widths, colours and
  row numbers that other programs set are kept but not shown. Text that contains something the
  editor can't edit is shown but can't be changed in the web app.
- [Mentions](designs/n4-mentions.md) of [groups](designs/n10-more-mentions.md) can't reach
  everyone: `gidora-users` can't be mentioned, and a group tells nobody when more than 50
  of its members can see the issue. Such a mention is saved without an error, as is one
  of a group without a role in the project. A group can be mentioned where it has a role
  in the project, not where it reaches the project only through a permission scheme or a
  security level. People can't turn off mentions of groups apart from other mentions.
- Search results show at most ten [columns](designs/f9-search-columns.md) besides the key
  and the summary. With more than eight columns they are cards, without headings to sort by.
  Not every heading can sort.
- [Shared filters](designs/a13-shared-filters.md) can be changed only by their owner, can't be shared with
  one person, and can't be sent by email regularly. The dialogs to delete a group or a role don't say that filters are shared with it.
- [Suggestions while typing JQL](designs/f10-jql-suggestions.md) find built-in statuses,
  types and priorities by their English names only, because JQL needs those. Dates have none.
- Projects can be deleted through the API only. Server administrators restore them, or
  delete them for good, on the Deleted projects page.
- Up to 0.2.0-rc.1, deleting a role, scheme or security level didn't look at deleted
  projects. One that used it now has the default role or permission scheme, or shows
  the issues to all its members. Gidora can't tell, so check the permissions of a
  project that was deleted that long ago when you restore it.
- Dates in searches count in UTC, also for [fields with a date and a time](designs/f7-date-time-fields.md).
  Those show the time zone of the browser. In the hour that repeats when clocks go back,
  a new value gets the first of the two times. The API can set the second.
- [Archived issues](designs/a17-archive.md) are brought back one at a time, each with its sub-tasks. The API can bring back up to 1,000 at once.
  Each project has its own list of them; no search covers the archives of several projects.
  An archived issue must be brought back before it can be deleted.

## Accessibility

Every page was checked with a keyboard, at high zoom and with an automatic
checker, but **nobody has tried a screen reader yet**. The
[accessibility design](designs/i5-accessibility-pass.md) lists what to try.

- On a phone or at high zoom, Tab goes through an issue's comments before some
  of its details.
- Issue forms mark required fields. Some other forms only flag missing values on save.
- On narrow screens, search results can only be sorted with JQL.

## Languages

All languages except English were translated by one AI model and reviewed by
another. No native speaker has checked them yet, so corrections are very welcome.
Messages about mistakes in JQL, and some other messages from the server, are only
in English.

## API

- [Screens](designs/f5-screens.md) only control forms and display. Hidden values
  remain readable through the API. [Screen operations](designs/a19-screen-operations.md)
  support global screens. Forms can require fields in addition to the shared field list.
  Use the API to name schemes and share them with another project. The older
  field configuration operations are unavailable.

- [Issue types](designs/a5-issue-types.md) keep the level they were added with. Only the API
  can read and change their properties. Refused changes to schemes say how many issues
  are in the way. You can change their type from search.

- [Priorities](designs/a10-priorities.md) have one name for all languages. The web app translates only the names of the first five. Every scheme follows the one global priority order, so a project can't order its priorities differently, and priorities have no properties yet. Computed priorities are not available.
- [Issue and workflow operations](designs/a24-issue-operations.md) omit legacy user conversion,
  the invalid JQL log and both issue limit reports. The picker has no recent views.
  ZIP listings exclude ZIP64 and directories over 1 MiB or 1000 entries.
  Workflow history starts with the next publication or rename. It shows at most 20 versions
  per workflow within 365 days. Validation reports the first blocking error.
- [Workflow schemes](designs/a18-workflow-schemes.md) have no drafts or background publication.
  Restore deleted projects before editing their shared scheme. Workflow changes apply
  immediately, unless they are [prepared as a draft](designs/s10-workflow-diagram.md).
  A workflow has one draft, which only the web app and our own operations know. Nothing compares
  it with the published workflow. The diagram is only for server administrators. A move can restrict
  [who can make it](designs/s7-more-move-rules.md) and
  [ask for fields](designs/f6-fields-on-transitions.md), a
  [comment and a resolution](designs/s8-comments-on-moves.md), and
  [change the assignee and fields afterwards](designs/s9-actions-after-moves.md). It cannot
  check field values, copy them between fields or call other systems, and the person
  who makes it isn't told beforehand what it changes. Only a move can change the resolution,
  and all projects share one list. The web app shows groups of rules inside other groups, but only
  the API can change them.

- Gidora covers about three quarters of the Jira Cloud REST API: on 28 December 2026, 520 of the 698
  operations in Atlassian's public descriptions of the platform and software APIs, without deprecated ones.
  Among the missing ones are plans, teams, drafts of workflow schemes, older field configurations, feature
  flags, security information and operations for marketplace apps.
  [`api/operations.json`](../api/operations.json) lists the operations that Gidora has, and
  [the decisions](compat/decisions.md) say where they differ.
  [More will follow](paths/README.md#rest-api).
- One client has been tested, [jira-cli](compat/clients.md).
- [Site webhooks](webhooks.md) use an administrator’s access. [Program webhooks](oauth.md#program-webhooks)
  use the access of the person who allowed them. They support a subset of JQL, omit version
  events and skip deletions of restricted issues and comments. Failed bodies show current data.
  Neither kind reports bulk changes, also not those of `archiveIssuesAsync`.
- [OAuth programs](oauth.md) use authorization codes with S256, or an account of their own with a secret. Registration is manual. There is no app marketplace, dynamic registration or identity service for programs. A program's own account can't be a server administrator.
- [Automation rules](automation.md) can run once a day on chosen weekdays for up to 100 issues.
  They can tell people and send signed web requests. They can't set request headers,
  write custom request bodies or look at what a field was before. Changes to many issues
  at once start none, and nobody is told when the server turns a rule off. Detailed server
  errors for queries and actions are in English.
- [Jira import](import-from-jira.md) reads visible Jira Cloud data
  once. It skips group memberships, and restricted comments unless a role or
  group has the same name.
  [Custom fields and sprints](designs/j3-import-fields-sprints.md) exclude
  unsupported types and sprints outside visible Scrum boards. Only one sprint
  stays active. [File and watcher import](designs/j4-import-files-watchers.md)
  skips files over the limit, files that the project has no room for, unavailable
  files, files of the wrong size and
  watches Jira hides. The history of an issue's sprints
  stays behind. Pictures inside
  texts show only their description, though their files come over. The check uses
  file sizes and watch counts only. Review the default permission scheme, field names
  and choices before importing, including choices from restricted issues. Other projects
  get them too until you limit the fields.
  Database copies contain original issue data. It was [tried with a real site](compat/observations/2026-12-28-larger-import.md)
  and 3,100 issues, but only one person. [History entries](designs/j7-import-links.md)
  about parents, links and work logs stay behind. Reading web links takes one request for each issue.
  The [import page](designs/j5-import-page.md) accepts only sites directly under
  atlassian.net. Enter the token again after a restart. Clearing the report
  leaves imported records in place. Resume unfinished projects with the command
  if you cleared the report.
- [Commits, builds and deployments](development.md) can't be searched, and nothing reacts to them. It wasn't tried with a real code host.
- The [archive](designs/a17-archive.md) has no export of archived issues, and `archiveIssuesAsync` takes up to 10,000 issues.
  The import from Jira doesn't mark anything as archived.

## Running it

- The programs for macOS and Windows aren't signed, so these systems warn about
  them. They are built automatically, but nobody has tried them yet.
- [Upgrading](../README.md#upgrade) from 0.1.0 and from each preview since is checked with made-up data. There
  is no way back to an older version except a copy of the database.
