# Import from Jira

Gidora can copy projects from a Jira Cloud site: issues with their keys, comments, history, files,
sprints, links, work logs and custom fields. It only reads from Jira and changes nothing there. Try it first with a
Gidora server that nobody uses yet.

> **The import brings a project over once.** It doesn't update it later. Decide on a day when people
> stop working in Jira, and import on that day.

## Before you start

- You need to be a server administrator in Gidora.
- In Jira, use an account that can see everything you want to bring over. Gidora gets what this account
  sees, and Jira doesn't say what it hides.
- [Create an API token](https://id.atlassian.com/manage-profile/security/api-tokens) for that account.
  Choose a short expiry. Gidora never saves it.
- The key of a project must be free in Gidora, with 2 to 10 capital letters or digits, starting with a letter, and no underscore.
- Create accounts in Gidora for the people who will work there, with the same email addresses as in Jira.
- Check that [files](../README.md#files-on-issues) have enough room. Files above the server's limit stay in Jira.
- Look at the permission scheme that new projects get. It decides who sees an imported project.

## On the page

1. Open **People**, then **Import from Jira**. Enter the address of the site, such as
   `https://example.atlassian.net`, your Jira email address and the token.
2. Choose the projects and check them. This writes nothing. The report says what comes over, what
   changes and what stays behind, with example issues.
3. Enter email addresses for people whose address Jira hides. Whoever has no account in Gidora gets
   an inactive one, so nobody gains access by accident.
4. Start the import. It continues when you close the browser. Until it is finished, only server
   administrators see the project. Watchers and web links take most of the time, because Jira gives
   them for one issue at a time: about 20 minutes for 3,000 issues.

After a restart of Gidora, enter the token again and choose **Resume**. Nothing is imported twice.

## On the command line

Useful for a large site, or without a browser. Start the matching version of the server once before. The token
is read from the keyboard, or from standard input.

```sh
export GIDORA_DATABASE_URL=...
gidora import-jira -site https://example.atlassian.net -email you@example.com -project SHOP -check -people people.csv
gidora import-jira -site https://example.atlassian.net -email you@example.com -project SHOP -people people.csv -admin admin@example.com
```

The first command writes everyone it found to `people.csv`. Fill in the missing addresses before the
second. `-admin` is your address in Gidora. Repeat a command that was interrupted, and it continues.
Files first go into the database. If you store them in a bucket, the server moves them there while it runs.

## What to expect

| In Jira | In Gidora |
| --- | --- |
| Keys, texts, labels, dates, priority, people, watchers, files | The same |
| Issue types | The same name if Gidora has it when the import starts. Otherwise Task, with a label such as `jira-type-feature`. So create the types you need first |
| Statuses | The same names, in a workflow where every move is allowed |
| History | Changes to fields that Gidora has |
| Custom fields | Text, numbers, dates, choices and people. Links, labels and cascading choices stay behind |
| Sprints | Those on Scrum boards. One stays active for each project |
| Restricted comments | Only if Gidora has a role or group with the same name. Jira often says Administrators where Gidora says Administrator, so create a group named Administrators to keep them |
| Issues with a security level | Only the project's administrators see them |
| Members | People with a role of their own in the project. Members of groups have to be added by hand. Apps are left out |
| Epics and sub-tasks | Keep their parent if it is in the same project. A sub-task whose parent isn't there becomes a Task |
| Links between issues | Come over. Links between two projects appear once both are imported, also on different days. Missing link types are added |
| Work logs, estimates, votes, links to web pages | The same. Restricted work logs follow the rule for comments. A vote counts once the account is active |
| Order on the board, levels above epics, colors and status of epics | Stay behind |
| Workflow rules, permissions, filters, dashboards, automation | Stay behind |

Names and choices of custom fields are visible in other projects too. Gidora keeps
the original data of each issue in the database, where the API doesn't show it. Protect backups
accordingly.

## Afterwards

- Compare a few issues with Jira, above all old ones and those with many comments.
- Activate the new accounts in **People**, and add the members of groups to the project.
- Revoke the API token in Jira.
- If something went wrong, delete the project in Gidora for good and import it again.

## If it stops

| Message | What to do |
| --- | --- |
| Check your Jira email address and token | The token expired, or belongs to another account |
| Check project access in Jira | The account can't see the project |
| Check the site and connection | Try again later. Jira limits how much it answers. Gidora waits when Jira asks for it, and gives up after a few tries |
| A project uses this key or used it before | Delete the project in Gidora for good, also from the deleted projects |

[Known gaps](known-gaps.md) lists the limits in detail.
