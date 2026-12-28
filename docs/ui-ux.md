# Interface guide

These rules apply to everything in `web/src`. They start from the guide of the
sibling project salescompel. See every shared component at `/components` in the
running app. `npm run check:ui` enforces the rules marked **(checked)**.

## Look

- Use Glacial Indifference where it covers the language. Otherwise use the
  [local fonts](translations/README.md#fonts) for that script.
- Black, white and thick rules carry the layout. **Red** is for links, actions
  and errors. **Green** is for where you are and for what is done. Never rely on
  color alone.
- Use the colors named in `web/src/style.css`, such as `text-muted`. Each has a
  light and a dark value. Don't use Tailwind's `dark:` classes: they follow the
  system, not the theme the person chose.
- The design is our own. Don't imitate Jira's.

## Forms

- Put inputs and buttons that belong on one line in a `FormRow`, with
  `FormField` around each input and `FormActions` around the buttons. They share
  lines for labels, controls and messages, so a button stays level with its
  input whatever the labels, hints and errors do. Never align a row by hand
  **(checked)**. The editor uses `<FormRow toolbar>` for the style list and
  its tools. Let groups of buttons wrap onto another line when space runs out.
- Use `TextInput`, `DateTimeInput`, `TextArea`, `SelectInput`, `SearchInput` and `RichTextEditor`, not raw elements **(checked)**. If you need
  another control, add it to `web/src/ui/` with `controlClass` from `field.ts`,
  so it has the same height.
- Use `SearchInput` for lists that people can make long, such as people, groups,
  projects, issues, fields, workflows and schemes. Give it `options` if the form
  has the list already, or a `search` from `web/src/ui/sources.ts`. Use
  `SelectInput` for short or fixed lists, such as roles, priorities and times.
  Don't decide by how many entries there are today.
- `SearchInput` stops a form from being sent while its text isn't one of the
  choices. A button that saves without a form calls `unchosen` first. Don't add
  a "Choose…" entry: a field without a choice is empty.
- Every control has a visible label. Hints and errors go through `FormField`,
  which connects them for screen readers. An error says how to fix the problem.
- A form has one primary button. It comes last in a dialog's footer, after Cancel.
- On an issue, change one value where it's shown with `InlineEdit`. Everywhere else
  editing opens a dialog **(checked)**. Nothing is saved until
  Save. Escape gives up a short value, but not a long text.

## Dialogs

- A page shows what is set, and a button opens a dialog to create or change it. A
  form that creates or edits doesn't stand in a page **(checked)**. Exceptions are listed
  with a reason in `web/scripts/check-ui.mjs`. Filters and buttons that act at once
  may stay.
- Show an error in the dialog, and that it was saved on the page. After saving, load
  the page's values without a spinner, or the button that opened the dialog is gone.
- Use `AppDialog` for creating, editing and confirming. Never use the browser's
  `alert`, `confirm` or `prompt` **(checked)**.
- Only the X, Escape and the dialog's own buttons close it. Clicking outside
  does nothing.
- Set `dirty` while there are unsaved changes. Then the X, Escape and leaving the
  page ask first. The footer gets `close` for a Cancel button that asks too.
- Anything else with unsaved changes calls `useUnsaved`.
- Focus starts at the first field and goes back to what opened the dialog.
- A dialog whose content has a heading of its own, such as a ticket over the board, uses
  `page`: the focus starts at that heading. Such a dialog has its place in the address.
- Use `large` with `tabs` for many settings. Put a `TabPanel` for each tab in the
  dialog, inside one form. Give a tab `error` when a field in it has one, and call
  `focusError` after a refused save: it opens the right tab. `dirty` covers all tabs.
- A dialog can open inside another. Put it after the outer one's form, not inside it.
- Tabs elsewhere use `useTabs`, `TabList` and `TabPanel`, like `ScreenTabs`.
- Buttons are for actions. What switches between views is a tab and looks like one:
  use `TabList`, or `AppButton` with `variant="tab"` where only narrow windows show
  one view at a time, as on boards. Filters that are on or off stay buttons with
  `aria-pressed`.

## Keyboards and screen readers

- The focus must never get lost. When a button goes away with what it did, move
  the focus on with `catchFocus`. Use `showMore` for "Show more" and
  `focusError` for a refused form. All are in `web/src/app/focus.ts`.
- A list stays on the page while more of it, or a new copy, is loading.
- Don't disable a button while its request runs, because that drops the focus.
  Ignore the second click instead.
- Buttons that repeat for each item say which one they belong to, with
  `aria-describedby` or a longer `aria-label` that contains the visible text.
- Forced colors remove backgrounds. Show what matters with a border or text too.
- A text field with suggestions keeps the focus and is a `combobox`, like `JqlInput`.
  Nothing is chosen at first, so Enter still sends the form. Announce how many there are,
  close only the list on Escape, and ignore keys while `isComposing`.

## Pages

- Start each page with `PageHeader`. Its slot holds the page's actions. Use
  `plain` for a title that people wrote. Set `pageTitle` for the browser tab.
- Keep what the person is looking at in the address, so links and reloads work.

## Loading, empty and failed

- Show `LoadingSpinner` where the content will appear, not over the whole page.
- An empty list says why with `EmptyState`, and offers the next step. Screen
  readers announce it, unless it's `quiet`.
- A failure says what went wrong and offers to try again. Never show old data
  beside an error, or an error as if it were an empty list.

## Languages and small screens

- All text comes from `web/src/locales/`, in every required language. Text that people
  wrote goes in `<bdi>` or gets `dir="auto"`, because it may run the other way.
- Names of built-in types, statuses and priorities go through `useNames`. Dates
  go through `useDates`.
- Use start and end, not left and right: `ms-2`, not `ml-2` **(checked)**.
- Look at new pages in German, for length, in Hebrew, for direction, and at
  phone width. Nothing may scroll sideways except a board.
- Buttons and links people tap are at least 44 pixels high.

## Tests

Browser tests find things by role and name, and wait for something to appear
rather than for a time. Check width as in `web/e2e/shell.spec.ts` and call
`checkPage(page)` from `web/e2e/helpers.ts` after the page or dialog has loaded.
It checks accessibility and compares the tops and heights of controls on
each line, allowing one pixel for rounding.
