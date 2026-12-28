# B2: Drag and drop

Issue: [#11](https://github.com/occupysaas/gidora/issues/11)

## Decisions

**One workflow.** Members can change to any other status. The transition
uses the target's ID and name. It goes through the same locked edit as other
fields. Done already determines resolution. Issues have no resolution date.

**One order per project.** Start each issue at its number times a billion.
A move divides the gap beside the anchor equally among the moving issues.
If the gap fills, double the window on each side until there is room to
spread the nearby cards in their old order. Even thousands of moves use
only a bigint per issue. In the worst case the whole order fits between
zero and the next issue number times a billion, even at the integer limit.
That upper bound also keeps concurrent creates at the end.

**Concurrent moves.** Read the gap and write ranks in one serializable
transaction. Two writers filling the same gap each change the range the
other read. PostgreSQL must serialize them or abort one, which retries
from a fresh snapshot. Overlapping writes and deadlocks retry too. A move
only updates existing rows and never locks the project. Rank and ID fix
the page boundary even if the last card is deleted.

**The board** previews moves immediately and sends them in order. If the
status saves but ranking fails, keep the saved status and original rank.
Dragging and the Move dialog use the same destinations among visible cards.

## Left for later

- Custom workflows and rank fields.
- Live updates from other people. Reload to see their moves.

## Later: no Move button on cards

Every card had a large Move button. It took room and suggested that cards can't be dragged.
On a phone it was the only place to drag from. Now:

- **Mouse:** drag from anywhere on the card. A click opens it.
- **Touch:** hold a card for 0.3 seconds, then drag. Moving earlier scrolls the page, and a
  tap opens the card.
- **Keyboard and screen readers:** the button is still there after each card, with the same
  dialog. It is only visible while it has the focus.
- **Without dragging:** the issue's page changes the status. Only the keyboard can change the
  order without dragging.
