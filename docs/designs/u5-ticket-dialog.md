# U5: Open a ticket in a dialog over the board

[Issue 365](https://github.com/occupysaas/gidora/issues/365)

## Decisions

- **One ticket, two frames.** The dialog shows the same component as the page `/browse/KEY`, so
  everything works in both and nothing can drift apart.
- **The address has the ticket:** `/board?project=BIKE&issue=BIKE-2`. So Back closes it, Forward
  and a link open it, and reloading keeps it. Closing it with the X goes back instead of
  adding an entry, where it can.
- **The card is still a link to the page.** Ctrl, Shift or the middle button open that in a new
  tab or window. The number at the top of the dialog leads there too.
- **The board is read again only if the ticket changed**, without a spinner. The focus goes
  back to the card. A large board then shows the first 100 cards of each column again.
- **Nothing typed is lost.** The X, Escape and Back ask first. Escape in an open field only
  gives up that field.
- **Links inside the ticket**, such as to a sub-task, open that one's page.

## Not chosen

- A click beside the dialog doesn't close it, as in all dialogs here.
- The same for search results: they stay links to pages, because people often go through them one by one
  in tabs. It can follow if someone asks.
