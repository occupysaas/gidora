# B8: Show other people's changes on boards and issues

[Issue 344](https://github.com/occupysaas/gidora/issues/344)

## Why

A board that someone left open showed how things were when it was loaded. In a meeting,
everyone had to reload to see what one person moved.

## What people see

An open board, backlog or issue shows what others change within a few seconds. Cards change
in place: the focus, the scroll position and the pages from "Show more" stay. Nothing is
announced or highlighted, because on a busy board that would never stop.

The page never changes while someone is in the middle of something:

- dragging a card, or while a move is being saved
- in a dialog, except that a ticket over a board follows its own changes
- editing a field, or writing a comment

It catches up a moment after that.

## Decision 1: the server says which issues changed, and pages read them

The stream of [N9](n9-live-notifications.md) has a new event, `changed`. Its data are IDs:

```json
[{"project": "10000", "issues": ["10012", "10013"]}, {"project": "10001"}]
```

Without `issues`, anything in the project may have changed, such as its sprints, its boards or
many issues at once. An empty list says that some events may have been missed.

Sending the change itself would need every rule about what someone can see a second time: private
comments, hidden fields and links to hidden issues. Pages read with the usual requests instead.

## Decision 2: only who can see an issue hears of it

Even an ID says that there is an issue and that someone is working on it. So the server asks the
database who of the connected people can see each changed issue. It gathers changes for a
second and asks once for all of them.

Triggers send who can see the issue along with its ID: project, security level and, if it
has a level, reporter and assignee. They do so for before and after the change. A deleted
issue can't be asked any more, and whoever just lost access has to hear that the card goes.

With 5,000 people connected, asking took 0.12 seconds for a change in one project, and 0.55 seconds when 200
projects changed in the same second.

Events about changes don't check the session, as there can be many. The end of a session is an
event of its own that does, and so does the beat every 25 seconds.

## Decision 3: PostgreSQL carries the changes

As for notifications, triggers call `pg_notify`, so no place in the code can be forgotten. They
work once for each statement, so a bulk change sends little. More than 20 issues in one
statement only name their projects.

**What it costs:** transactions with a `NOTIFY` commit one after the other. N9 accepted that for
the few that make notifications. Now it's all that change issues. How many fit in a second depends
on how fast the disk confirms a write: hundreds on a slow one, thousands on a good one. Gidora is far
from that, even with thousands of people.

Adding, changing or deleting 50,000 issues in one statement took as long with the triggers as without them.

## Decision 4: many people on a large board

A change reaches everyone at once, and a large board takes several requests. So each page

- waits up to two seconds, at random
- rests afterwards for ten seconds, or ten times as long as reading took if that is more. A slow
  server is asked less.
- waits while its tab is hidden, and reads once when it's shown again
- waits longer after each error, up to five minutes, and keeps what it shows

If something happened on the page while it was reading, it throws the answer away and reads again.

Loading only the changed cards would be less work for the server, but a card's place, the counts, the
sums and the filters of a board depend on the others too.

## Not covered

- Search, dashboards and reports still need a reload.
- Changes of permissions, workflows, and names of statuses, types and people arrive with the
  next change of an issue in the project, or a reload.
- An epic follows all changes in its project, but not issues of other projects in it.
- Where there is no stream, pages don't update. See
  [the guide](../notifications.md#while-gidora-is-open) for what it needs.
