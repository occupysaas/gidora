# H7: Cards of programs on issues

[Issue 346](https://github.com/occupysaas/gidora/issues/346)

## Why

Other systems know things about an issue: whether the invoice is paid, whether the customer's contract still
runs. The [study of apps](h5-app-study.md) looked at ways to show this on the issue, and chose a small
card that the program sends and Gidora draws. [Development information](a26-development-info.md) already does so for builds and commits.

## What a card holds

| Part | Limit |
| --- | --- |
| Title | Required. One line, 255 characters |
| State | Optional. Good, in progress, needs attention or problem |
| Lines of name and value | Up to 10. 100 characters for a name, 255 for a value |
| Address where the title leads | Optional. Complete HTTPS or HTTP address |

Gidora adds the program's name and when it sent the card. Everything is plain text, so there is nothing
to run, and nothing loads from elsewhere when someone opens the issue. The program never
learns who looks at it.

**The state is one of four, not free text,** so that Gidora can translate it and show it with a sign, not only
by color. Other words belong in the title or a line.

**One card for each program on an issue.** Sending again replaces it. With several, programs would
have to tidy up old ones, and issues would fill up. All cards of an issue are shown, by the names of the programs,
so that they don't change places. There are at most as many as registered programs, and an administrator decides about those.

## Who may do what

- **Send:** a program with the new permission `send:gidora-cards`, through its [own account](h6-program-accounts.md) or a
  person who agreed. The account must see the issue, as for development information. Its own permission, because showing a card doesn't
  need the right to edit or delete issues. A token of a person can't send one.
- **Read:** everyone who sees the issue. A program reads and removes only its own card.
- An archived issue keeps its cards, and they can't be changed.

A card stays when the program is turned off, with its age, and goes when the program is deleted.

**A card isn't a change to the issue.** It isn't in the history, doesn't change the issue's update time, tells nobody
and starts no rules. Programs may send often. Whoever wants to tell people writes a comment. Open pages show the new card by themselves.

## Operations

Our own, since the published ones have nothing like it: `GET /rest/gidora/1/issue/{issueIdOrKey}/cards` for the
page, and `GET`, `PUT` and `DELETE` on `…/card` for the program.

## Left out

- Buttons, pictures and charts, or a card that loads when it is looked at.
- Finding issues by their cards.
- An order among updates sent at the same time. The last one to arrive counts.
- Cards on boards and in lists.
