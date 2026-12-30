# A29: Moving issues to another project

[Issue 353](https://github.com/occupysaas/gidora/issues/353)

## Why

An issue in the wrong project had to be written again. Its comments, files and history were lost,
and every link to it led nowhere useful.

## Decisions

**One more kind of bulk change.** The published API moves issues with `submitBulkMove`, so there is
one way for one issue and for a thousand. Each issue moves with its sub-tasks in one transaction.
It moves completely or not at all, and the others go on. The same request inside one project changes types. That is an edit, so it also needs `EDIT_ISSUES`.

**Who can do it.** It needs the new permission `MOVE_ISSUES` in the old project and `CREATE_ISSUES`
in the new one. When upgrading, everybody who has `DELETE_ISSUES` gets `MOVE_ISSUES`, since for the people of the
old project a moved issue is as good as gone. Replacing a value that the issue already has (`retain: false`) needs
`EDIT_ISSUES` in the old project too.

**The issue stays the same one.** It keeps its ID, and so its links, files, comments, work, history,
watchers and votes. Only its number is new. The old key leads to it everywhere: in addresses, the
API, searches and commits, also after the old project's key changes. An issue that returns gets its old
number back. No other issue ever gets that number. The old key stops working when the old project is deleted.

**Sub-tasks always come along,** because they can't be in another project than their parent. They keep
their type if the new project has it, and otherwise get its first type for sub-tasks. Nobody is asked about their required
fields. A sub-task that moves alone needs a parent there, or becomes a standard issue.

**The issues in an epic stay** and lose it, unless the same change moves them too. Then they are
together again afterwards. An epic can have hundreds of them, so taking them along silently would be a surprise.

**What can't come along:**

| Part | In the new project |
| --- | --- |
| Status | Kept if the workflow has it. Otherwise the chosen one, or the first with `inferStatusDefaults` |
| Security level | Kept if the project has it. Otherwise its default. Without a default it has to be chosen. This goes for each sub-task too, unless its parent has a level there |
| Components, versions | Those with the same name |
| Choices of custom fields | Those with the same text. Others are set aside, and are back when the issue returns. Values of fields that the project doesn't have stay stored |
| Assignee | Removed if they can't be assigned or can't see the issue there. A given one takes their place |
| Priority | Kept if offered, otherwise the default |
| Sprint | Left |

**Required fields** of the new project's form for new issues must have a value. A given value only fills empty
ones, unless the request says `retain: false`. Only fields on that form can be given. For time tracking the value is the original estimate.

**Hidden parts stop a move.** If an issue has sub-tasks, comments or work that the person can't see, it stays,
and the message says why. In the new project other people have the roles, so the move could reveal
them to people that the author didn't mean, and nobody would notice.

**The history** has one entry, from the old key to the new. It doesn't name the old project, which
the people in the new one may not know. Webhooks and automation hear nothing, as with all bulk changes.
Boards and backlogs of both projects show the change at once.

**In the app** it is an action for selected issues in a search. The dialog asks only for what the new project
really needs: the new type for each old one, a status that is missing, and required fields that some issue lacks.

## Left out

Undo: moving back does the same, except for the sprint and components. A Move button on the issue
page can follow if people ask for it.
