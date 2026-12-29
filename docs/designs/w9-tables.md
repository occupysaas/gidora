# W9: Tables in the text editor

[Issue 352](https://github.com/occupysaas/gidora/issues/352)

## Why

A table from the API or an import was a placeholder, and nobody could write one here.

## Decisions

**The published format, all of its structure.** `table`, `tableRow`, `tableHeader` and `tableCell`
with `colspan` and `rowspan`. A cell can have everything that a text can have.

- **Merged cells are shown and stay merged** when rows and columns are added or deleted around
  them. The editor can't merge or split cells. Few need it, and it would take more tools.
- **Kept but not shown:** widths of columns, colours, numbered rows and the layout of the
  table. Pasting inside the editor loses them, like other attributes that Gidora doesn't know.
- **Still a placeholder:** a table without cells, with impossible spans or with more than 20,000
  places for cells. It is kept unchanged, and the text around it can be edited. A browser
  could run out of memory over a small text that claims a huge table.
- An empty cell gets an empty paragraph when the text is saved, since the cursor needs one.
- If rows have different lengths, editing the text fills the short ones with empty cells.

**The package `prosemirror-tables`** (MIT), from the authors of the editor. Spans, selecting cells
and pasting from spreadsheets are where a table of our own would go wrong. Its left and right
arrow keys assume text from left to right, so Gidora has its own.

**One button adds a table** of three by three, with a row of headings. When the cursor is in a
table, a second toolbar offers rows, columns, headings and deleting. Its buttons are
pictures with a name, since words took five lines on a phone. There are no tables inside tables
to add, but those that exist are kept.

**Keys.** Tab and Shift+Tab go to the next and previous cell. After the last one, Tab leaves the editor
as everywhere else, so nobody is caught in it. Arrow keys move between cells, with Shift they select
them, and Delete then empties them.

**The first letter decides the direction** of the columns, as in a paragraph. Without letters it is the
direction of the page.

**Wide tables scroll** inside the text, on phones too. The page itself doesn't.

**Emails** quote a table with a line for each row and ` | ` between its cells.

## Left for later

Merging and splitting cells, widths and colours.
