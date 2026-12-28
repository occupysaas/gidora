# Roadmap

This page splits the work into items that several people can build at once. Each
item has a one-page brief here and an issue labeled `path`.

**Status:** [1.0.0-rc.1](https://github.com/occupysaas/gidora/releases/tag/v1.0.0-rc.1) is out to try. What is left
before 1.0.0 is under [Release](#release), and what comes later under
[After 1.0.0](#after-100). All other items on this page are done.

## Next

### Jira import

Track J is the [Jira import](https://github.com/occupysaas/gidora/issues/39), and has
[one design](../designs/jira-import.md) for all of it. Only the "Needs" column
decides the order: an item can be claimed when everything it needs has merged. GitHub
shows the same on each issue as "Blocked by".

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [J1 Read a Jira site and report](j1-jira-check.md) | Large | nothing |  | [#126](https://github.com/occupysaas/gidora/issues/126) |
| [J2 Import projects and issues](j2-import-issues.md) | Large | J1 |  | [#127](https://github.com/occupysaas/gidora/issues/127) |
| [J3 Import custom fields and sprints](j3-import-fields-sprints.md) | Medium | J2 |  | [#128](https://github.com/occupysaas/gidora/issues/128) |
| [J4 Import files and watchers](j4-import-files-watchers.md) | Medium | J2 |  | [#129](https://github.com/occupysaas/gidora/issues/129) |
| [J5 Page to run an import](j5-import-page.md) | Large | J2 |  | [#130](https://github.com/occupysaas/gidora/issues/130) |
| [J6 Try it with a real Jira, and a guide](j6-import-check-guide.md) | Small | J3, J4 | maintainer-only | [#131](https://github.com/occupysaas/gidora/issues/131) |
| [J7 Import parents, links, work logs and votes](j7-import-links.md) | Medium | J6 |  | [#289](https://github.com/occupysaas/gidora/issues/289) |

### Improvements to finished areas

What the areas under [After 0.1.0](#after-010) left open. The same rules apply: only
"Needs" decides the order.

| Item | Size | Needs | Issue |
|---|---|---|---|
| [S6 Rename workflows, and safe saves](s6-workflow-names.md) | Small | nothing | [#133](https://github.com/occupysaas/gidora/issues/133) |
| [S7 More rules for who can make a move](s7-more-move-rules.md) | Medium | nothing | [#134](https://github.com/occupysaas/gidora/issues/134) |
| [S8 Comment and resolution during a move](s8-comments-on-moves.md) | Medium | nothing | [#135](https://github.com/occupysaas/gidora/issues/135) |
| [S9 Actions after a move](s9-actions-after-moves.md) | Medium | nothing | [#136](https://github.com/occupysaas/gidora/issues/136) |
| [S10 Workflow diagram and drafts](s10-workflow-diagram.md) | Large | S6 | [#137](https://github.com/occupysaas/gidora/issues/137) |
| [S11 Limits for board columns](s11-column-limits.md) | Small | nothing | [#138](https://github.com/occupysaas/gidora/issues/138) |
| [S12 Several boards for a project](s12-several-boards.md) | Large | S11 | [#139](https://github.com/occupysaas/gidora/issues/139) |
| [P8 Restore projects from the trash](p8-restore-projects.md) | Medium | nothing | [#140](https://github.com/occupysaas/gidora/issues/140) |
| [P9 More choices for permission schemes](p9-scheme-choices.md) | Small | nothing | [#141](https://github.com/occupysaas/gidora/issues/141) |
| [P10 Move your own cards on the board](p10-move-own-cards.md) | Small | nothing | [#142](https://github.com/occupysaas/gidora/issues/142) |
| [P11 Comments for a role or group only](p11-private-comments.md) | Large | nothing | [#143](https://github.com/occupysaas/gidora/issues/143) |
| [P12 Search by group with membersOf()](p12-members-in-search.md) | Small | nothing | [#144](https://github.com/occupysaas/gidora/issues/144) |
| [P13 Speed with large projects](p13-large-projects.md) | Medium | nothing | [#145](https://github.com/occupysaas/gidora/issues/145) |
| [F7 Fields with a date and a time](f7-date-time-fields.md) | Medium | nothing | [#146](https://github.com/occupysaas/gidora/issues/146) |
| [F8 Different choices for each project](f8-field-contexts.md) | Large | nothing | [#147](https://github.com/occupysaas/gidora/issues/147) |
| [F9 Choose the columns of search results](f9-search-columns.md) | Medium | nothing | [#148](https://github.com/occupysaas/gidora/issues/148) |
| [F10 Suggestions while typing JQL](f10-jql-suggestions.md) | Medium | nothing | [#149](https://github.com/occupysaas/gidora/issues/149) |
| [N7 Daily summary, quiet hours and settings for a project](n7-quiet-notifications.md) | Large | nothing | [#150](https://github.com/occupysaas/gidora/issues/150) |
| [N8 More for email](n8-email-choices.md) | Medium | nothing | [#151](https://github.com/occupysaas/gidora/issues/151) |
| [N9 Notifications while the app is open, and on devices](n9-live-notifications.md) | Medium | nothing | [#152](https://github.com/occupysaas/gidora/issues/152) |
| [N10 Mention groups, and mentions in custom fields](n10-more-mentions.md) | Medium | nothing | [#153](https://github.com/occupysaas/gidora/issues/153) |
| [L6 Several sign-in providers](l6-several-providers.md) | Medium | nothing | [#154](https://github.com/occupysaas/gidora/issues/154) |
| [L7 Create and deactivate accounts from the provider](l7-deactivate-from-provider.md) | Large | nothing | [#155](https://github.com/occupysaas/gidora/issues/155) |
| [L8 Groups and signing out with more providers](l8-provider-groups-signout.md) | Medium | nothing | [#156](https://github.com/occupysaas/gidora/issues/156) |
| [W5 Thumbnails, and pictures inside texts](w5-pictures.md) | Large | nothing | [#157](https://github.com/occupysaas/gidora/issues/157) |
| [W6 Files while creating an issue](w6-files-on-create.md) | Small | nothing | [#158](https://github.com/occupysaas/gidora/issues/158) |
| [W7 Search for issues with files](w7-search-files.md) | Small | nothing | [#159](https://github.com/occupysaas/gidora/issues/159) |
| [W8 Limits and storage for files](w8-file-storage.md) | Large | nothing | [#160](https://github.com/occupysaas/gidora/issues/160) |
| [B5 Manage sprints in the web app](b5-manage-sprints.md) | Medium | nothing | [#161](https://github.com/occupysaas/gidora/issues/161) |
| [B6 Choose the sprint on an issue](b6-sprint-field.md) | Small | nothing | [#162](https://github.com/occupysaas/gidora/issues/162) |
| [B7 Estimates](b7-estimates.md) | Medium | nothing | [#163](https://github.com/occupysaas/gidora/issues/163) |

### New areas

Tracks R, M, H and A. The same rules apply: only "Needs" decides the order.

#### Reports and dashboards

| Item | Size | Needs | Issue |
|---|---|---|---|
| [R1 What issues were like on a day](r1-report-history.md) | Medium | nothing | [#197](https://github.com/occupysaas/gidora/issues/197) |
| [R2 Sprint reports](r2-sprint-reports.md) | Large | R1 | [#198](https://github.com/occupysaas/gidora/issues/198) |
| [R3 Velocity and progress over time](r3-progress-reports.md) | Medium | R1 | [#199](https://github.com/occupysaas/gidora/issues/199) |
| [R4 Dashboards in the server](r4-dashboards.md) | Large | A13 | [#201](https://github.com/occupysaas/gidora/issues/201) |
| [R5 Arrange dashboards in the app](r5-dashboard-pages.md) | Large | R4 | [#202](https://github.com/occupysaas/gidora/issues/202) |
| [R6 Reports on dashboards](r6-report-gadgets.md) | Medium | R2, R3, R5 | [#203](https://github.com/occupysaas/gidora/issues/203) |

#### Automation

| Item | Size | Needs | Issue |
|---|---|---|---|
| [M1 Rules in the server](m1-automation-rules.md) | Large | nothing | [#204](https://github.com/occupysaas/gidora/issues/204) |
| [M2 Page to manage rules](m2-automation-pages.md) | Large | M1 | [#205](https://github.com/occupysaas/gidora/issues/205) |
| [M3 Rules on a schedule](m3-scheduled-rules.md) | Medium | M1 | [#206](https://github.com/occupysaas/gidora/issues/206) |
| [M4 Rules that send email or web requests](m4-rule-messages.md) | Medium | M1, H1 | [#208](https://github.com/occupysaas/gidora/issues/208) |

#### Webhooks and apps

| Item | Size | Needs | Issue |
|---|---|---|---|
| [H1 Webhooks in the server](h1-webhooks.md) | Large | nothing | [#207](https://github.com/occupysaas/gidora/issues/207) |
| [H2 Page to manage webhooks](h2-webhook-pages.md) | Medium | H1 | [#209](https://github.com/occupysaas/gidora/issues/209) |
| [H3 Let other programs act for someone (OAuth 2.0)](h3-oauth-apps.md) | Large | nothing | [#210](https://github.com/occupysaas/gidora/issues/210) |
| [H4 Webhooks that programs register](h4-app-webhooks.md) | Medium | H1, H3 | [#211](https://github.com/occupysaas/gidora/issues/211) |
| [H5 Which kinds of apps are possible](h5-app-study.md) | Medium | H3 | [#212](https://github.com/occupysaas/gidora/issues/212) |

#### REST API

| Item | Size | Needs | Issue |
|---|---|---|---|
| [A4 Links between issues](a4-issue-links.md) | Medium | nothing | [#213](https://github.com/occupysaas/gidora/issues/213) |
| [A5 Issue types that administrators define](a5-issue-types.md) | Large | nothing | [#214](https://github.com/occupysaas/gidora/issues/214) |
| [A6 Epics and sub-tasks](a6-epics-subtasks.md) | Large | A5 | [#215](https://github.com/occupysaas/gidora/issues/215) |
| [A7 Components](a7-components.md) | Medium | nothing | [#216](https://github.com/occupysaas/gidora/issues/216) |
| [A8 Versions and releases](a8-versions.md) | Large | nothing | [#217](https://github.com/occupysaas/gidora/issues/217) |
| [A9 Log work and track time](a9-time-tracking.md) | Large | nothing | [#218](https://github.com/occupysaas/gidora/issues/218) |
| [A10 Priorities that administrators define](a10-priorities.md) | Medium | nothing | [#219](https://github.com/occupysaas/gidora/issues/219) |
| [A11 Links from issues to other pages](a11-web-links.md) | Small | A4 | [#220](https://github.com/occupysaas/gidora/issues/220) |
| [A12 Votes on issues](a12-issue-likes.md) | Small | nothing | [#221](https://github.com/occupysaas/gidora/issues/221) |
| [A13 Share saved filters](a13-shared-filters.md) | Medium | nothing | [#200](https://github.com/occupysaas/gidora/issues/200) |
| [A14 Change many issues at once](a14-bulk-changes.md) | Large | nothing | [#222](https://github.com/occupysaas/gidora/issues/222) |
| [A15 Data that programs keep on issues and projects](a15-stored-properties.md) | Medium | nothing | [#223](https://github.com/occupysaas/gidora/issues/223) |
| [A16 Pictures and categories for projects](a16-project-details.md) | Medium | nothing | [#224](https://github.com/occupysaas/gidora/issues/224) |
| [A17 Archive issues and projects](a17-archive.md) | Medium | nothing | [#225](https://github.com/occupysaas/gidora/issues/225) |
| [A18 A workflow for each issue type](a18-workflow-schemes.md) | Large | A5 | [#226](https://github.com/occupysaas/gidora/issues/226) |
| [A19 Published operations for screens](a19-screen-operations.md) | Large | A5 | [#228](https://github.com/occupysaas/gidora/issues/228) |
| [A20 Which fields each project has](a20-field-schemes.md) | Medium | A19 | [#229](https://github.com/occupysaas/gidora/issues/229) |
| [A21 Who hears of what, for each project](a21-notification-schemes.md) | Medium | nothing | [#230](https://github.com/occupysaas/gidora/issues/230) |
| [A22 Log of administrative changes, and server settings](a22-audit-log.md) | Medium | nothing | [#231](https://github.com/occupysaas/gidora/issues/231) |
| [A23 Remaining operations for people, roles and security](a23-people-operations.md) | Medium | nothing | [#232](https://github.com/occupysaas/gidora/issues/232) |
| [A24 Remaining operations for issues, search and workflows](a24-issue-operations.md) | Medium | nothing | [#233](https://github.com/occupysaas/gidora/issues/233) |
| [A25 Remaining operations for boards](a25-board-operations.md) | Medium | S12 | [#234](https://github.com/occupysaas/gidora/issues/234) |
| [A26 Commits, builds and deployments on issues](a26-development-info.md) | Large | H3 | [#235](https://github.com/occupysaas/gidora/issues/235) |

### Before 1.0.0

What has to happen before 1.0.0. The same rules apply: only "Needs" decides the
order.

#### Interface

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [U1 Line up fields, lists and buttons](u1-line-up-controls.md) | Medium | nothing |  | [#290](https://github.com/occupysaas/gidora/issues/290) |
| [U2 Search for a person or thing instead of entering its ID](u2-search-to-choose.md) | Large | nothing |  | [#291](https://github.com/occupysaas/gidora/issues/291) |
| [U3 A large dialog with tabs](u3-large-dialog.md) | Medium | nothing |  | [#292](https://github.com/occupysaas/gidora/issues/292) |
| [U4 Create and edit in dialogs everywhere](u4-edit-in-dialogs.md) | Large | U2, U3 |  | [#293](https://github.com/occupysaas/gidora/issues/293) |
| [U5 Open a ticket in a dialog over the board](u5-ticket-dialog.md) | Medium | U3 |  | [#365](https://github.com/occupysaas/gidora/issues/365) |

#### Database

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [D1 Store email addresses in lower case](d1-lowercase-emails.md) | Medium | nothing |  | [#294](https://github.com/occupysaas/gidora/issues/294) |
| [D2 Check the indexes](d2-check-indexes.md) | Large | nothing |  | [#295](https://github.com/occupysaas/gidora/issues/295) |
| [D3 Faster search for parts of names and texts](d3-faster-text-search.md) | Medium | D2 |  | [#296](https://github.com/occupysaas/gidora/issues/296) |

#### Languages

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [I6 Get ready for many languages](i6-many-languages.md) | Large | nothing |  | [#297](https://github.com/occupysaas/gidora/issues/297) |
| [I7 Spanish, Catalan, Italian, Romanian and Dutch](i7-romance-dutch.md) | Large | I6 |  | [#298](https://github.com/occupysaas/gidora/issues/298) |
| [I8 Danish, Finnish, Norwegian, Swedish and Hungarian](i8-nordic-hungarian.md) | Large | I6 |  | [#299](https://github.com/occupysaas/gidora/issues/299) |
| [I9 Bulgarian, Croatian, Czech, Polish, Slovak, Slovenian and Ukrainian](i9-slavic.md) | Large | I6 |  | [#300](https://github.com/occupysaas/gidora/issues/300) |
| [I10 Chinese, Japanese, Korean, Thai and Vietnamese](i10-east-asian.md) | Large | I6 |  | [#301](https://github.com/occupysaas/gidora/issues/301) |
| [I11 Greek, Hindi, Indonesian and Turkish](i11-greek-hindi-more.md) | Large | I6 |  | [#302](https://github.com/occupysaas/gidora/issues/302) |

#### Security

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [K1 Slow down repeated sign-in attempts](k1-sign-in-limits.md) | Medium | nothing |  | [#303](https://github.com/occupysaas/gidora/issues/303) |
| [K2 Review who can see and change what](k2-review-access.md) | Large | nothing |  | [#304](https://github.com/occupysaas/gidora/issues/304) |
| [K3 Review content that comes from outside](k3-review-outside-content.md) | Large | nothing |  | [#305](https://github.com/occupysaas/gidora/issues/305) |
| [K4 Safer settings, builds and releases](k4-secure-releases.md) | Medium | nothing |  | [#306](https://github.com/occupysaas/gidora/issues/306) |
| [K5 Security policy for 1.0.0](k5-security-policy.md) | Small | K1, K2, K3, K4 | maintainer-only | [#307](https://github.com/occupysaas/gidora/issues/307) |

#### Release

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [E5 Check upgrades from every preview](e5-upgrade-from-previews.md) | Small | nothing |  | [#335](https://github.com/occupysaas/gidora/issues/335) |
| [K6 Decide the open code scanning alerts](k6-code-scanning.md) | Small | nothing | maintainer-only | [#336](https://github.com/occupysaas/gidora/issues/336) |
| [I12 Translate the messages for pictures and categories](i12-translate-new-messages.md) | Medium | nothing |  | [#337](https://github.com/occupysaas/gidora/issues/337) |
| [E6 Bring the documents up to date for 1.0.0](e6-docs-for-1-0.md) | Small | nothing |  | [#338](https://github.com/occupysaas/gidora/issues/338) |
| [E7 Reword the page of the repository](e7-repository-page.md) | Small | nothing | maintainer-only | [#339](https://github.com/occupysaas/gidora/issues/339) |
| [E4 Release 1.0.0-rc.2, then 1.0.0](e4-release-1-0.md) | Medium | E5, E6, E7, I12, K6 | maintainer-only | [#340](https://github.com/occupysaas/gidora/issues/340) |
| [I13 Try Gidora with a screen reader](i13-screen-reader.md) | Medium | nothing |  | [#341](https://github.com/occupysaas/gidora/issues/341) |
| [E8 Try the macOS and Windows programs, and a restore](e8-try-programs-and-backup.md) | Small | nothing |  | [#342](https://github.com/occupysaas/gidora/issues/342) |

### After 1.0.0

These can start now, but 1.0.0 doesn't wait for them. The same rules apply.

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [L9 Let people reset a forgotten password](l9-forgotten-password.md) | Medium | nothing |  | [#343](https://github.com/occupysaas/gidora/issues/343) |
| [B8 Show other people's changes on boards and issues](b8-live-boards.md) | Large | nothing |  | [#344](https://github.com/occupysaas/gidora/issues/344) |
| [H6 Programs with an account of their own](h6-program-accounts.md) | Large | nothing |  | [#345](https://github.com/occupysaas/gidora/issues/345) |
| [H7 Cards of programs on issues](h7-program-cards.md) | Medium | H6 |  | [#346](https://github.com/occupysaas/gidora/issues/346) |
| [H8 An example program and a guide](h8-example-program.md) | Small | nothing |  | [#347](https://github.com/occupysaas/gidora/issues/347) |
| [A27 People's pictures in the app, and unused uploads](a27-peoples-pictures.md) | Medium | nothing |  | [#348](https://github.com/occupysaas/gidora/issues/348) |
| [A28 More commands of jira-cli](a28-more-jira-cli.md) | Medium | nothing |  | [#349](https://github.com/occupysaas/gidora/issues/349) |
| [J8 Try a larger import from Jira](j8-larger-import.md) | Medium | nothing | maintainer-only | [#350](https://github.com/occupysaas/gidora/issues/350) |
| [L10 Try SCIM with a real provider](l10-scim-provider.md) | Medium | nothing |  | [#351](https://github.com/occupysaas/gidora/issues/351) |
| [W9 Tables in the text editor](w9-tables.md) | Large | nothing |  | [#352](https://github.com/occupysaas/gidora/issues/352) |
| [A29 Move issues to another project in bulk](a29-move-issues.md) | Large | nothing |  | [#353](https://github.com/occupysaas/gidora/issues/353) |

## After 0.1.0

These five areas are finished:
[workflows](https://github.com/occupysaas/gidora/issues/33) (S),
[permissions](https://github.com/occupysaas/gidora/issues/34) (P),
[custom fields and screens](https://github.com/occupysaas/gidora/issues/35) (F),
[notifications](https://github.com/occupysaas/gidora/issues/36) (N) and
[single sign-on](https://github.com/occupysaas/gidora/issues/42) (L). So are
[attachments](w4-attachments.md) and [sprints](b4-sprints.md).

| Item | Size | Needs | Issue |
|---|---|---|---|
| [S1 Statuses in the database](s1-statuses-in-database.md) | Medium | nothing | [#68](https://github.com/occupysaas/gidora/issues/68) |
| [S2 Workflows and transitions in the server](s2-workflows.md) | Large | S1 | [#69](https://github.com/occupysaas/gidora/issues/69) |
| [S3 Workflow editor](s3-workflow-editor.md) | Large | S2 | [#70](https://github.com/occupysaas/gidora/issues/70) |
| [S4 Board columns](s4-board-columns.md) | Medium | S2 | [#71](https://github.com/occupysaas/gidora/issues/71) |
| [S5 Rules for status changes](s5-transition-rules.md) | Medium | S2, P4 | [#74](https://github.com/occupysaas/gidora/issues/74) |
| [P3 Named permissions in the server](p3-named-permissions.md) | Medium | nothing | [#72](https://github.com/occupysaas/gidora/issues/72) |
| [P4 Roles that administrators define](p4-custom-roles.md) | Medium | P3 | [#73](https://github.com/occupysaas/gidora/issues/73) |
| [P5 Groups that administrators manage](p5-groups.md) | Medium | P3 | [#75](https://github.com/occupysaas/gidora/issues/75) |
| [P6 Permission schemes](p6-permission-schemes.md) | Large | P4, P5 | [#76](https://github.com/occupysaas/gidora/issues/76) |
| [P7 Security levels for issues](p7-issue-security.md) | Large | P6 | [#77](https://github.com/occupysaas/gidora/issues/77) |
| [F1 Custom fields in the server](f1-custom-fields.md) | Large | nothing | [#78](https://github.com/occupysaas/gidora/issues/78) |
| [F2 Page to manage custom fields](f2-manage-fields.md) | Medium | F1 | [#79](https://github.com/occupysaas/gidora/issues/79) |
| [F3 Custom fields on issues](f3-fields-on-issues.md) | Medium | F1 | [#80](https://github.com/occupysaas/gidora/issues/80) |
| [F4 Search by custom fields](f4-search-custom-fields.md) | Medium | F1 | [#81](https://github.com/occupysaas/gidora/issues/81) |
| [F5 Screens](f5-screens.md) | Large | F3 | [#82](https://github.com/occupysaas/gidora/issues/82) |
| [F6 Fields during a status change](f6-fields-on-transitions.md) | Medium | F5, S2 | [#83](https://github.com/occupysaas/gidora/issues/83) |
| [N1 Watching issues](n1-watching.md) | Medium | nothing | [#84](https://github.com/occupysaas/gidora/issues/84) |
| [N2 Notifications in the server](n2-notification-events.md) | Large | N1 | [#85](https://github.com/occupysaas/gidora/issues/85) |
| [N3 Notifications in the app](n3-notification-list.md) | Medium | N2 | [#86](https://github.com/occupysaas/gidora/issues/86) |
| [N4 Mentions](n4-mentions.md) | Medium | N2 | [#87](https://github.com/occupysaas/gidora/issues/87) |
| [N5 Email](n5-email.md) | Large | N2 | [#88](https://github.com/occupysaas/gidora/issues/88) |
| [N6 Settings for notifications](n6-notification-settings.md) | Small | N3, N5 | [#89](https://github.com/occupysaas/gidora/issues/89) |
| [L1 Sign in with OpenID Connect in the server](l1-openid-sign-in.md) | Medium | nothing | [#90](https://github.com/occupysaas/gidora/issues/90) |
| [L2 Sign-in button and linked accounts](l2-openid-pages.md) | Small | L1 | [#91](https://github.com/occupysaas/gidora/issues/91) |
| [L3 Check with zeroauthy, and a setup guide](l3-openid-provider-check.md) | Medium | L2 | [#92](https://github.com/occupysaas/gidora/issues/92) |
| [L4 New accounts and required single sign-on](l4-openid-accounts.md) | Medium | L2 | [#93](https://github.com/occupysaas/gidora/issues/93) |
| [L5 Groups from the identity provider](l5-openid-groups.md) | Medium | L4, P5 | [#94](https://github.com/occupysaas/gidora/issues/94) |

## Tracks for 0.1.0

Items under "In order" are done one at a time, left to right. Independent items
can be claimed whenever the items they need have merged.

| Track | In order | Independent | Area |
|---|---|---|---|
| C: Core | C1 → C2 → C3 → C4 | C5 | server skeleton, API contract, app shell, CI |
| W: Issues | W1 → W2 → W3 | W4 | issue pages, forms and comments |
| B: Boards | B1 → B2 → B3 → B4 | none | board, backlog and sprints |
| Q: Search | Q1 → Q2 → Q3 → Q4 | none | JQL, search API, filters |
| P: Projects and people | P1 → P2 | none | project settings, users and roles |
| A: REST API | none | A1, A2, A3 | API endpoints and client checks |
| I: Languages and accessibility | none | I1, I2, I3, I4, I5 | message catalogs, accessibility |
| E: Release | E1 → E2 → E3 | none | packaging, release tooling, first-run docs |

## Items for 0.1.0

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [C1 App skeleton and CI](c1-skeleton-ci.md) | Large | nothing | maintainer-only | [#1](https://github.com/occupysaas/gidora/issues/1) |
| [C2 API contract and mock data](c2-api-contract.md) | Large | C1 | maintainer-only | [#2](https://github.com/occupysaas/gidora/issues/2) |
| [C3 Database, sign-in and projects](c3-database-signin-projects.md) | Large | C2 | maintainer-only | [#3](https://github.com/occupysaas/gidora/issues/3) |
| [C4 Issue create, read and edit](c4-issue-core.md) | Large | C3 | maintainer-only | [#4](https://github.com/occupysaas/gidora/issues/4) |
| [C5 App shell and shared form components](c5-app-shell.md) | Large | C2 | maintainer-only, independent | [#5](https://github.com/occupysaas/gidora/issues/5) |
| [W1 Issue page](w1-issue-page.md) | Medium | C5 | open | [#6](https://github.com/occupysaas/gidora/issues/6) |
| [W2 Create and edit forms](w2-issue-forms.md) | Medium | W1, C4 | open | [#7](https://github.com/occupysaas/gidora/issues/7) |
| [W3 Comments and activity](w3-comments-activity.md) | Medium | W2 | open | [#8](https://github.com/occupysaas/gidora/issues/8) |
| [W4 Attachments](w4-attachments.md) | Medium | W1, C4 | independent, after 0.1.0 | [#9](https://github.com/occupysaas/gidora/issues/9) |
| [B1 Board](b1-board.md) | Medium | C4, C5 | open | [#10](https://github.com/occupysaas/gidora/issues/10) |
| [B2 Drag and drop with status changes](b2-drag-drop.md) | Medium | B1 | open | [#11](https://github.com/occupysaas/gidora/issues/11) |
| [B3 Backlog](b3-backlog.md) | Medium | B2 | open | [#12](https://github.com/occupysaas/gidora/issues/12) |
| [B4 Sprints](b4-sprints.md) | Large | B3 | after 0.1.0 | [#13](https://github.com/occupysaas/gidora/issues/13) |
| [Q1 JQL parser](q1-jql-parser.md) | Medium | C4 | open | [#14](https://github.com/occupysaas/gidora/issues/14) |
| [Q2 Search API](q2-search-api.md) | Medium | Q1 | open | [#15](https://github.com/occupysaas/gidora/issues/15) |
| [Q3 Search page](q3-search-page.md) | Medium | Q2, C5 | open | [#16](https://github.com/occupysaas/gidora/issues/16) |
| [Q4 Saved filters](q4-saved-filters.md) | Small | Q3 | open | [#17](https://github.com/occupysaas/gidora/issues/17) |
| [P1 Project list and settings](p1-project-pages.md) | Medium | C5, C3 | open | [#18](https://github.com/occupysaas/gidora/issues/18) |
| [P2 Users and roles](p2-users-roles.md) | Medium | P1, A2 | open | [#21](https://github.com/occupysaas/gidora/issues/21) |
| [A1 Fields, priorities and statuses API](a1-metadata-api.md) | Medium | C4 | independent | [#19](https://github.com/occupysaas/gidora/issues/19) |
| [A2 Users and groups API](a2-users-groups-api.md) | Medium | C4 | independent | [#20](https://github.com/occupysaas/gidora/issues/20) |
| [A3 Checks with real API clients](a3-client-checks.md) | Medium | C4 | independent | [#22](https://github.com/occupysaas/gidora/issues/22) |
| [I1 German translation review](i1-german-review.md) | Small | C5 | independent | [#23](https://github.com/occupysaas/gidora/issues/23) |
| [I2 French translation review](i2-french-review.md) | Small | C5 | independent | [#24](https://github.com/occupysaas/gidora/issues/24) |
| [I3 Brazilian Portuguese translation review](i3-brazilian-portuguese-review.md) | Small | C5 | independent | [#25](https://github.com/occupysaas/gidora/issues/25) |
| [I4 Hebrew translation review](i4-hebrew-review.md) | Small | C5 | independent | [#26](https://github.com/occupysaas/gidora/issues/26) |
| [I5 Keyboard and screen-reader pass](i5-accessibility-pass.md) | Medium | C5 | independent | [#27](https://github.com/occupysaas/gidora/issues/27) |
| [E1 Demo data and Docker Compose](e1-demo-compose.md) | Medium | C4, C5 | maintainer-only | [#28](https://github.com/occupysaas/gidora/issues/28) |
| [E2 Release pipeline](e2-release-pipeline.md) | Medium | E1 | maintainer-only | [#29](https://github.com/occupysaas/gidora/issues/29) |
| [E3 First-run docs and 0.1.0](e3-first-release.md) | Medium | E2, W3, B3, Q4, P2, A1, A3, I1, I2, I3, I4, I5 | maintainer-only | [#30](https://github.com/occupysaas/gidora/issues/30) |

The live status is always the issue list:
`gh issue list -R occupysaas/gidora --label path --limit 100`.

## Later

Some operations of the public API descriptions aren't planned. Besides those marked as
deprecated there, these groups stay out:

- **They only work inside apps for Atlassian's cloud. H5 looks at what could take their place.** App data policies, App migration, App properties, Dynamic modules, Issue custom field configuration (apps), Issue custom field options (apps), Issue custom field values (apps), JQL functions (apps), UI modifications (apps), Migration of Connect modules to Forge, Issue panels, Service Registry, Workflow transition rules, Jira expressions, Agents.
- **They belong to paid plans, licenses or services that Gidora doesn't have.** Application roles, License metrics, Plans, Teams in plan, Classification levels, Project classification levels, Policies, Issue redaction, Project templates, Project features, Project email.
- **They connect other products. A26 covers code, builds and deployments first.** Feature Flags, DevOps Components, Operations, Remote Links, Security Information.

If you need something that has no item, open an issue and say what it's for.

## Claiming

- **Claim:** comment `claiming` on the issue. The maintainer confirms by adding
  `claimed` and assigning you.
- **First comment wins.** A `claiming` comment holds the item, and its track if
  the item is in order, until the maintainer confirms or declines it.
- **Release:** comment `released` if you stop. The maintainer then removes
  `claimed`. When a claim goes quiet, the maintainer asks before releasing it.
- **The latest word counts.** `released`, or `declined` from the maintainer,
  cancels the claims before it.
- **Finish:** the pull request says `Closes #<issue>`.

## Free items

An item is free when all of these hold:

- its issue is open, with no `claimed` label and no waiting `claiming` comment
- every item it needs has merged
- no other in-order item in its track is claimed or waiting (independent items
  and those under [Next](#next) ignore this rule and don't count toward it)
- it isn't `maintainer-only`, unless you are the maintainer

## Database migrations

A new migration takes its number when its branch merges: the next one after the
latest on `main`. Don't reserve numbers.
