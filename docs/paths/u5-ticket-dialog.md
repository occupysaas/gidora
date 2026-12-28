# U5: Open a ticket in a dialog over the board

Issue: [#365](https://github.com/occupysaas/gidora/issues/365), part of [Before 1.0.0](README.md#before-100)

- **Track:** U, Interface
- **Size:** Medium
- **Needs:** [U3](u3-large-dialog.md)

## Scope

- A click on a card on the board or in the backlog opens the ticket in a dialog, with everything its page has. The board stays behind it.
- Closing it goes back to the same place, and the card shows what changed.
- The ticket's own page stays, for links, new tabs and reloading.

## Out of scope

- Search results and other lists.

## Code areas

- `web/src/boards`
- `web/src/issues`

[The design](../designs/u5-ticket-dialog.md) settles the decisions.
