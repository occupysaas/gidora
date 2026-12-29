# Changelog

## Unreleased

- [Programs can show a card on an issue](docs/oauth.md#show-a-card-on-an-issue), with a title, a state, a few lines and a link.
- [Programs can have an account of their own](docs/oauth.md#an-account-of-its-own), so a build server no longer depends on a person's access. A secret can be replaced without a break.
- [Issues can move to another project](docs/designs/a29-move-issues.md): select them in a search and choose Move to another project. Sub-tasks, comments and files come along, and the old numbers keep leading to them. Everybody who can delete issues in a project can also move them out of it.
- [Boards, backlogs and issues show what others change](docs/designs/b8-live-boards.md) within a few seconds, without a reload. They wait while you drag, type or have a dialog open.
- [Forgot your password?](docs/designs/l9-forgotten-password.md) on the sign-in page sends a link to set a new one, if [email](docs/email.md) is set up.
- [A picture stands beside people's names](docs/designs/a27-peoples-pictures.md): the first letter, or the drawing that they chose in Account.
- The dialogs of projects, issue types and priorities list all uploaded pictures and can delete them. Each can have 20.
- [Managing accounts and groups with SCIM](docs/single-sign-on.md#authentik) is tested with a real provider, authentik, and the guide says how to set it up.
- [Tables](docs/designs/w9-tables.md) in descriptions and comments can be written, changed and pasted from a spreadsheet. Those from the API or an import are shown, with merged cells.
- [The import from Jira](docs/import-from-jira.md) was tried with 3,100 issues, and shows how far it is while it reads watchers and web links.
- Work logs and the server's information write times like Jira, and issues without work have no time spent.
- [An example program](docs/example-program.md) shows step by step how to sign people in and receive webhooks.

## 1.0.0-rc.3

The third release candidate of 1.0.0, to try out. See the [known gaps](docs/known-gaps.md)
and the [security policy](SECURITY.md). [Upgrading](README.md#upgrade) from
1.0.0-rc.2, 1.0.0-rc.1, 0.2.0-rc.1 or 0.1.0 keeps everything. Make a copy of the database
first, because there is no way back.

- A click on a card opens the ticket [in a dialog](docs/designs/u5-ticket-dialog.md) over the board or the backlog. Back closes it, and its number leads to its own page.
- Cards on the board and in the backlog are simply dragged: with a mouse from anywhere on the card, and on a phone after holding it for a moment. The Move button is gone from sight. It appears when the keyboard reaches it.
- [Restoring a copy](README.md#restore-a-copy) is described step by step, and was tried with files in the database and in a bucket.
- `compose.yaml` passes on the settings for a [bucket](README.md#store-files-in-a-bucket).

## 1.0.0-rc.2

The second release candidate of 1.0.0, to try out. See the [known gaps](docs/known-gaps.md)
and the [security policy](SECURITY.md). [Upgrading](README.md#upgrade) from
1.0.0-rc.1, 0.2.0-rc.1 or 0.1.0 keeps everything. Make a copy of the database first,
because there is no way back.

- [Pictures](README.md#pictures-and-categories): projects, issue types and priorities can show an uploaded picture or one of the drawings. A project without one shows the first letter of its name. People choose a drawing on Your account, which programs that use the API show beside their name.
- [Categories](README.md#pictures-and-categories) group the list of projects. Server administrators make them, and whoever manages a project can put it in one.
- [25 more operations of the API](docs/designs/a16-project-details.md) cover pictures, project categories, project types, recently opened projects, and checks for project keys and names.
- The new texts are in all 31 languages. AI translated and reviewed them. Questions in Greek now end with the Greek question mark.
- Upgrades from 0.1.0, 0.2.0-rc.1 and 1.0.0-rc.1 are each checked automatically.
- [Known gaps](docs/known-gaps.md) and the guides were compared with the program and corrected.

## 1.0.0-rc.1

A release candidate of 1.0.0, to try out. See the [known gaps](docs/known-gaps.md)
and the [security policy](SECURITY.md). [Upgrading](README.md#upgrade) from
0.2.0-rc.1 or 0.1.0 keeps everything. Make a copy of the database first,
because there is no way back.

- [Security problems](SECURITY.md) are reported in private. The latest release gets fixes, and the one before it for 90 days. The warning not to use Gidora for sensitive data is gone.
- Gidora now speaks [Spanish, Catalan, Italian, Romanian and Dutch](docs/designs/i7-romance-dutch.md), [Danish, Finnish, Norwegian, Swedish and Hungarian](docs/designs/i8-nordic-hungarian.md), [Bulgarian, Croatian, Czech, Polish, Slovak, Slovenian and Ukrainian](docs/designs/i9-slavic.md), [Chinese, Japanese, Korean, Thai and Vietnamese](docs/designs/i10-east-asian.md), and [Greek, Hindi, Indonesian and Turkish](docs/designs/i11-greek-hindi-more.md). AI translated and reviewed them, so corrections from people who speak them are very welcome.
- Release downloads and tests are now built with Go 1.27.5 or later, which fixes known vulnerabilities in Go itself.
- [Settings](docs/designs/u4-edit-in-dialogs.md) show their values, and a button opens a dialog to change them. So do projects, board columns, file limits and your password.
- [Search to choose](docs/designs/u2-search-to-choose.md): type part of a name to choose people, groups, projects, issues, workflows and other long lists. No field asks for an account ID any more.
- [Content from outside](docs/designs/k3-review-outside-content.md) was reviewed. Requests that arrive very slowly are ended, the command that imports from Jira only connects to public addresses, and deleting an issue type no longer blocks other changes in rare cases.
- [Who can see and change what](docs/designs/k2-review-access.md) was reviewed for every operation. No problems were found, and a new test repeats the check for operations that come later.
- [Running Gidora safely](docs/security.md) is a new guide. With an HTTPS address in `GIDORA_URL`, browsers no longer use the site without it. In the new `compose.yaml` Gidora's container can't change its own files.
- [Choosing an issue](docs/designs/d3-faster-text-search.md) by typing a part of its key or title is much faster on large sites. If PostgreSQL has the extension `pg_trgm`, Gidora adds it and an index at the next start, which can take some seconds.
- [Repeated wrong passwords](docs/sign-in-limits.md) are refused for up to 15 minutes, and administrators see them in the log. Behind a proxy, set `GIDORA_PROXIES`.
- [Large sites are faster](docs/designs/d2-check-indexes.md): notifications open sooner, and deleting issues and projects is much faster.
- [Dialogs](docs/designs/u3-large-dialog.md) can be large, with tabs, and open others inside them. Saving opens the tab with the first error. Tabs no longer look like buttons.
- [Languages](docs/designs/i6-many-languages.md) load on demand. Translators can check plural forms and list missing or outdated messages with notes.
- [Email addresses](docs/designs/d1-lowercase-emails.md) are now stored and returned in lower case, including existing addresses.
- [Fields and buttons](docs/designs/u1-line-up-controls.md) stay level when labels wrap or errors appear. Long issue tabs wrap on narrow screens.
- [Import from Jira](docs/import-from-jira.md) was tried with a real Jira Cloud site and has a guide. Jira’s own apps no longer become members, and the report counts issues that lose their epic.
- [Import from Jira](docs/import-from-jira.md) brings epics, sub-tasks, links between issues, links to web pages, work logs, estimates and votes.
- [Import from Jira](docs/import-from-jira.md) was tried with a real Jira Cloud site and has a guide. Jira’s own apps no longer become members.
- [Fields by project](docs/designs/a20-field-schemes.md) shows which fields each issue type has and why they are required. Administrators can share field lists and replace choices through the API.
- [Issue and workflow APIs](docs/designs/a24-issue-operations.md) let clients fetch comments and changes together, check JQL, list ZIP entries, inspect assignments and read saved workflow versions.
- [Program webhooks](docs/oauth.md#program-webhooks) send signed updates about work you can see. Check their count in Account and revoke access to stop them.

- [Commits, builds and deployments](docs/development.md) can show on issues. A program that an administrator allows sends them.
- [Quick filters](docs/designs/a25-board-operations.md) narrow boards and backlogs. Combine filters and share the view by copying its address.
- [People and security APIs](docs/designs/a23-people-operations.md) let clients find eligible people and projects, change personal settings, replace role members and manage issue security levels.
- [Reports on dashboards](docs/designs/r6-report-gadgets.md) show sprint burndown, velocity, issues by status and issues created and finished. Each reader sees their own numbers and can open the full report.

- [Workflow schemes](docs/designs/a18-workflow-schemes.md) let projects share a default workflow and choose different workflows for individual issue types.

- [Screens](docs/designs/a19-screen-operations.md) now have tabs on issue forms, pages and workflow moves. Administrators can share screen choices across projects or make a project copy.

- [OAuth programs](docs/oauth.md) can ask to act on your behalf. Review and revoke their access in Account.

- [Archive](docs/designs/a17-archive.md) issues or whole projects that you no longer need. They leave searches, boards and
  lists, and nobody can change them, but links to them keep working. Those who manage the project can
  bring them back at any time.
- [Notification schemes](docs/notifications.md#who-hears-of-what) let administrators choose for each project who hears of which
  changes, including new and edited issues, edited comments and logged work. Every project starts with a scheme that
  works as before. [Tell people](docs/notifications.md#tell-people-about-an-issue) sends a message about an issue without a comment.
- [Automation rules](docs/automation.md#tell-people) can notify people in the app and by email. Server administrators can also send signed web requests.
- [Bulk changes](docs/designs/a14-bulk-changes.md) let you edit, change the status of, watch, stop watching or delete up to 1,000 search results. Follow progress, stop a job or see which issues failed.

- [Time tracking](docs/designs/a9-time-tracking.md) adds estimates and work entries to issues.
  You can limit an entry to a role or group and search or sort by time.

- [Scheduled rules](docs/automation.md#schedules) can remind people or update up to 100 matching issues on the days you choose.

- [Versions](docs/designs/a8-versions.md): plan what a project releases, with dates and an order, and see how
  far each version is. Issues say which versions they affect and which fix them. Releasing a version can
  move its unfinished issues to another one, and two versions can become one. JQL has `fixVersion`,
  `affectedVersion` and functions such as `releasedVersions()`, search results have two more columns,
  and the import from Jira brings versions along. The default screen gets both fields, which show only in
  projects that have versions. Other screens stay as they are until an administrator adds them.
- [Reports over time](docs/designs/r3-progress-reports.md): each project has a page with its velocity, which compares what was
  planned and finished in the last ten closed sprints, and with its issues by status on each day. Each saved
  filter has a page with the issues created and finished by week or day. Open them from the board, the backlog, the
  closed sprints and the search.
- [Dashboards](docs/designs/r5-dashboard-pages.md): put the results of a filter, your open issues, the number of issues for
  each status, person, label or other value, and texts on one page. Arrange them in up to three
  columns, also by keyboard and on a phone. Share a dashboard, copy one, or use it as your home page. Without one,
  the home page shows your open issues, recent changes and your projects. The [dashboard API](docs/designs/r4-dashboards.md)
  can do the same. Reports on dashboards will follow.
- [Web links](docs/designs/a11-web-links.md) let you add, edit and remove links on an issue. Each title shows the destination host beside it.
- [Issue votes](docs/designs/a12-issue-likes.md) let readers vote, withdraw a vote and see who voted.
  Search with `voter = currentUser()` or `votes > 0` and sort by the Votes column.
- [Automation rules](docs/designs/m1-automation-rules.md): when an issue is new, changed, moved or
  commented on, a rule can set fields, assign it, move it and add a comment, if a JQL query matches.
  Administrators of a project add, try and change rules [on a page](docs/designs/m2-automation-pages.md) that
  the project links to. It also says why a rule stopped and what it did, as the
  [guide](docs/automation.md) shows. A rule has only the rights of the person who saved it, and the history says that a rule did it.
- [Components](docs/designs/a7-components.md): divide a project into parts such as “Shop”, and give an
  issue one or more. A component can have a lead, and can choose who gets new issues created
  without an assignee. JQL finds them with `component = Shop`, search results have a column for
  them, and the import from Jira brings them along. The default screen gets the field, which shows only in
  projects that have components. Other screens stay as they are until an administrator adds it.
- [Sprint reports](docs/designs/r2-sprint-reports.md): the active sprint and each closed one have a page with a
  burndown, by estimates or by number of issues, also as a table. For a closed sprint it lists what was finished,
  not finished, and added or removed after it began. Open it from the board, the backlog or the closed
  sprints. Gidora now keeps when a sprint is started. Reports on older sprints use the start date.
- [Epics and sub-tasks](docs/designs/a6-epics-subtasks.md): put issues in an epic, and divide an
  issue into sub-tasks. Pages of issues show what is above and below, cards show their epic, and
  JQL finds children with `parent = DEMO-1`. Sub-tasks stay in the sprint of their parent.
  Existing projects keep their types: to get the new ones, choose the default issue type
  scheme on the project's page. Deleting an issue that has sub-tasks now needs `deleteSubtasks=true`.
- [Shared filters](docs/designs/a13-shared-filters.md): share a saved filter with a project, a role in
  it, a group or everyone signed in, star the filters of others, and give a filter to someone
  else. Everyone finds only issues that they can see, and a query that names something hidden
  from its reader isn't shown to them. Server administrators can choose the default columns.
- [Groundwork for reports](docs/designs/r1-report-history.md): Gidora can work out which status, sprint
  and estimate each issue had on a day. Nothing in the app shows it yet. From this version on it
  keeps when a status changed its category, also after the status is deleted.
- [Several boards for a project](docs/designs/s12-several-boards.md): administrators of a project
  add, rename and delete boards, each with columns and limits of its own and, if they like,
  a JQL filter. Sprints, the backlog and the order of the issues stay shared. The present
  board keeps its address, ID and columns.
- [Groups and signing out with more providers](docs/designs/l8-provider-groups-signout.md): Gidora
  finds groups inside another claim (`realm_access.roles`), and asks the provider's userinfo
  endpoint if the ID token has none. The sign-in settings show what went wrong with groups.
  With `GIDORA_OIDC_SIGN_OUT=true`, signing out leads on to the provider: see the
  [guide](docs/single-sign-on.md#sign-out-at-the-provider-too).
- [Links between issues](docs/designs/a4-issue-links.md): say that an issue blocks, duplicates,
  causes or relates to another one. Both show it, and an issue names the open issues that
  block it. JQL finds them with `issue in linkedIssues(DEMO-1)`. Server administrators can add,
  rename and delete link types. Nobody sees a link to an issue that they can't see. The new
  permission to link issues goes to everyone who can edit them.
- [Page to manage webhooks](docs/designs/h2-webhook-pages.md): server administrators add, test,
  change, turn off and delete webhooks in the web app. It explains what is wrong, lists the
  deliveries of the last seven days, and sends one again. What was sent isn't kept.
- [Faster with large projects](docs/designs/p13-large-projects.md): searches for watchers,
  words, sprints and people no longer slow down or time out with 100,000 issues. A board
  with more than 1,000 issues shows more of each column on demand, so every card can be reached.
- [More choices for emails](docs/designs/n8-email-choices.md): Gidora can sign in to a mail server with OAuth 2.0.
  Server administrators can put the text of comments in emails, which is off at first. While
  passwords are turned off, they can send people an invitation instead of a password link.
- [Mention groups](docs/designs/n10-more-mentions.md): type @ and a group's name to tell its members about an
  issue. This works for groups with a role in the project, and for up to 50 people who can see
  the text. Long text fields can mention people and groups too.
- [Your own issue types](docs/designs/a5-issue-types.md): server administrators add, rename
  and delete issue types and choose their icons. Schemes say which types a project offers,
  in which order, and which one new issues start with. Deleting a type gives its issues
  another one. Existing projects keep Task, Bug and Story.
- [Webhooks](docs/designs/h1-webhooks.md): tell other systems about changes to issues, comments,
  files, sprints and projects, signed and with repeated tries. They send all that an
  administrator can see, also comments that only some people can read.
  `GIDORA_WEBHOOK_NETWORKS` opens networks that aren't public: see the [guide](docs/webhooks.md).
- [Notifications while the app is open, and on devices](docs/designs/n9-live-notifications.md):
  they appear at once and all tabs agree. If a server administrator allows it, people can
  also turn on alerts in each browser, which appear when Gidora is closed. A proxy must
  not collect the answers of one address: see the [guide](docs/notifications.md).
- [Accounts from the provider](docs/designs/l7-deactivate-from-provider.md): a sign-in
  provider can add, change and deactivate accounts and fill groups with SCIM 2.0. This
  starts when a server administrator makes an access token for it in the sign-in settings.
  People shows who manages an account.
- Searches with custom fields answer faster and no longer time out on a busy server. Gidora
  turns off PostgreSQL's query compilation (`jit`) for its own connections. To keep it, add
  `?jit=on` to the database address.
- [Different choices for each project](docs/designs/f8-field-contexts.md): give a custom
  field other choices and a default value for some projects or issue types, or limit it to
  them. Values that no longer fit are kept. Choices for some projects
  only are known only to people who see one of these projects or an issue with the choice.
- [Several sign-in providers](docs/designs/l6-several-providers.md): add more OpenID Connect
  providers with `GIDORA_OIDC_PROVIDERS`. People link and remove them on their account page.
  Email domains name the providers they trust, and one provider decides about groups.
  Existing settings, links and callback addresses stay as they are.
- [Workflow diagram and drafts](docs/designs/s10-workflow-diagram.md): see a workflow as a
  picture, also by keyboard, and prepare changes as a draft that server administrators
  share. Issues follow the published workflow until someone publishes the draft.
- [Quieter notifications](docs/designs/n7-quiet-notifications.md): get one email a day
  instead of one for each event, choose quiet hours and your time zone, and choose
  something else for single projects. Everything stays as it was until you change it.
- [Actions after a move](docs/designs/s9-actions-after-moves.md): a move, or creating an
  issue, can also assign someone and set, extend or clear fields. Server administrators
  choose this in the workflow. Remove a field or choice from these actions before deleting it.
- [Pictures in descriptions and comments](docs/designs/w5-pictures.md): paste, drop or
  choose them while writing, and describe them for people who can't see them. The files
  of an issue have previews. An API client can only refer to files of the same issue.
- [Fields with a date and a time](docs/designs/f7-date-time-fields.md), in forms, on issues,
  in the history and in searches. Everyone sees and enters them in the time zone of their
  browser. An import from Jira brings them over.
- [Limit a comment to a role or group](docs/designs/p11-private-comments.md) when adding
  or editing it or moving an issue. Others don't see it, hear of it or find it counted.
  The Jira import keeps such comments if a role or group has the same name.
- [Estimates](docs/designs/b7-estimates.md): choose a number field for a project, and the
  board and the backlog add it up for each column and sprint. Change an estimate right on
  the backlog. The API has the published operations for a board's estimates.
- [Comment and choose a resolution](docs/designs/s8-comments-on-moves.md) while moving an
  issue. Screens can require both. Server administrators manage the list of resolutions.
  Issues that are already finished stay "Done".
- [Suggestions while typing JQL](docs/designs/f10-jql-suggestions.md): fields, operators,
  functions and values, by keyboard or pointer. They only show what you can see.
- [Combine rules for who can make a move](docs/designs/s7-more-move-rules.md): people,
  groups and permissions besides roles, and any or all of them. The issue page says
  what a missing move needs. Remove a group from these rules before deleting it.
- [Choose the columns of search results](docs/designs/f9-search-columns.md) and their order.
  Links keep them, and so can saved filters.
- [Choose the permission scheme for new projects](docs/designs/p9-scheme-choices.md)
  and grant issue permissions to people named in custom fields.
- [Move your own board cards](docs/designs/p10-move-own-cards.md) when a permission scheme lets you change their status.
- Project administrators can set [column limits](docs/designs/s11-column-limits.md).
  Board headings flag too few or too many issues. Cards still move freely.
- [Find issues with or without files](docs/designs/w7-search-files.md) in simple search or JQL.
- [Choose a sprint](docs/designs/b6-sprint-field.md) when creating an issue or on its page.
- Server administrators can [check and import Jira Cloud projects](docs/designs/j5-import-page.md)
  from People. After a restart, enter the Jira token again to resume.
- Server administrators can search people fields with `membersOf("Team")`.
- Choose files when creating an issue and retry any that failed to upload.
- Preview a Jira Cloud import with `gidora import-jira -check`. It lists what would
  come over, change or stay behind, and saves a private CSV of people to fill in the
  addresses that Jira hides. Omit `-check` to [import or resume](docs/designs/j2-import-issues.md)
  projects, people, workflows, issues, comments, history,
  [custom fields and sprints](docs/designs/j3-import-fields-sprints.md), and
  [files and watchers](docs/designs/j4-import-files-watchers.md). The check
  counts files above the server limit.
- Server administrators can restore deleted projects, or delete them for good, on the
  new Deleted projects page. Roles, schemes, workflows and choices that a deleted
  project still uses can no longer be deleted.
- Rename workflows. When two people change a project's workflow, its board columns or a
  shared status at the same time, the second one is told instead of overwriting the first.
- [Look back at closed sprints](docs/designs/b5-manage-sprints.md) with their issues,
  put planned ones in order, and leave finished issues out of the backlog. Deleting a
  closed sprint now needs the permission to administer the project, also in the API.

## 0.2.0-rc.1

A preview of 0.2.0, to try out. It still isn't ready for sensitive data or the open
internet: see the [known gaps](docs/known-gaps.md) and the
[security policy](SECURITY.md). [Upgrading](README.md#upgrade) from 0.1.0 keeps
everything. Make a copy of the database first, because there is no way back.

- **Workflows.** Server administrators can define statuses and moves, and switch a
  project's workflow. A move can be limited to some roles, the assignee or the
  reporter, and can ask for fields.
- **Sprints.** Plan them on the backlog page, start one and complete it. The board
  then shows the active sprint. Boards without sprints stay as they are.
- **Boards** can have any number of columns, with several statuses in one.
- **Custom fields** for text, numbers, dates, choices and people, on issues, in the
  history and in searches. Screens choose the fields, their order and which are
  required, by project and issue type.
- **Files** on issues, stored in the database, with up to 25 MiB each. The setting
  `GIDORA_ATTACHMENT_MB` changes that.
- **Notifications** in the app and by [email](docs/email.md) about assignments, status
  changes, comments and mentions. People choose what reaches them, and which issues
  they watch.
- **Permissions.** Define project roles, groups and permission schemes. Project
  settings say why someone has a permission.
- **Issue security.** Limit an issue to the people in a security level.
- **[Single sign-on](docs/single-sign-on.md)** with an OpenID Connect provider. It can
  also create accounts, fill groups and replace passwords. `gidora allow-passwords`
  turns passwords back on.
- **Search** by sprint, watcher, security level and custom fields.
- **The REST API** covers all of this. The list of possible moves no longer contains
  moves that someone isn't allowed to make.

## 0.1.0

The first preview, made for feedback on the interface. It isn't ready for real
work: see the [known gaps](docs/known-gaps.md) and the
[security policy](SECURITY.md).

- **Projects** with three roles: Administrator, Member and Viewer. A project is
  only visible to its members and to server administrators.
- **Issues** with rich text, comments and a history of changes.
- **A board** with drag and drop, which also works by keyboard and on a phone.
- **A backlog** for each project.
- **Search** with simple controls or JQL, and private saved filters.
- **People:** invitations and password resets by link, without email.
- **Five languages:** English, German, French, Brazilian Portuguese and Hebrew,
  with right-to-left layouts. Light and dark themes.
- **A REST API** that follows part of the Jira Cloud REST API, checked with
  [jira-cli](docs/compat/clients.md).
- **Demo data** and a Docker Compose file to try it out.
