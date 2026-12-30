# Notifications

[Email](email.md) has its own guide. This one is about who hears of a change, about messages
between people, about pages that are open, and about alerts on devices.

## Who hears of what

Each project uses a notification scheme. It says for each event, such as a new issue or an
edited comment, who hears of it: the assignee, the reporter, the watchers, the project lead,
a role, a group, a person, or the people in a field.

At first every project uses the default scheme. It tells new assignees, and tells watchers of
changes of the status and of new comments. A server administrator edits schemes under
**Account → People → Notification schemes** and chooses one on the page of the project. People who manage
the project see its scheme there.

- People's own settings come first, and nobody hears of an issue, comment or work entry that
  they can't see.
- Nobody hears of their own changes, and one change gives each person one notification.
- Mentions always count, whatever the scheme says.
- Roles and groups tell nobody if they reach more than 100 people in total for a change. Name single
  people, or choose a smaller group.

## Tell people about an issue

**Tell people** on an issue sends a message to its assignee, reporter or watchers, or to
chosen people and groups. It needs the permission to add comments. Only people who can see the
issue get it, and the sender doesn't learn who that is. A message has up to 1,000 characters and
100 recipients. Each person can send 30 in an hour, to 1,000 recipients in total.

## While Gidora is open

New notifications appear within a second or so, and what someone reads in one tab is read in
the others. Boards, backlogs and issues also [show what others change](designs/b8-live-boards.md).
For this, each browser keeps one connection open to `/rest/gidora/1/news`. When
that isn't possible, pages ask for notifications once a minute instead, and boards and issues
need a reload.

A proxy in front of Gidora must

- pass on that address at once, without collecting (buffering) or compressing the answer
- allow at least 60 seconds without data. Gidora sends something every 25 seconds.
- use HTTPS, which browsers need for sharing one connection between tabs

HTTP/2 between browser and proxy is a good idea, but not needed.

Each connection takes about 30 kB of memory and one open file. A process accepts 5,000, and
10 for each account. Allow it enough open files, such as with `ulimit -n 10000`.

Gidora hears of changes through its own connection to PostgreSQL. `GIDORA_DATABASE_URL` must
lead to the database itself, or to a pooler that gives each client a connection for the
whole session. One that shares connections between transactions loses the news, and then an
open page can be ten minutes behind.

## Alerts on devices

A browser can show an alert while Gidora is closed, such as "DEMO-12 – Someone mentioned
you". Titles, comments and names are never in it.

This is off at first, because the alerts go through a service of the browser's maker. It
can't read them, but learns when this server sends something to which browser. To allow it,
an administrator opens **Account → People → Alerts on devices**. After that each person can
press **Turn on in this browser** on their account page.

- The site needs HTTPS. Set `GIDORA_URL` to its address, which also tells the services whom
  to contact.
- The server must reach the internet on port 443 directly. It connects only to public
  addresses.
- Alerts follow the choices "In the app and on devices" and "Only in the app", also for
  single projects. In quiet hours nothing is sent, not even later.
- They end when someone signs out in that browser, gets a new password elsewhere or is
  deactivated. When a session just expires, they go on after signing in again there.
- An alert that can't be delivered is tried up to four times within an hour. The log has the
  reasons.

The key that signs alerts is in the database, in `push_settings`. With a new database, or
another key, everyone has to turn alerts on again. Keep backups private: whoever has one
could send alerts to the devices in it.
