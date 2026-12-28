# Email

Gidora can send notifications, password links and invitations through your own
mail server. Without one it works as before.

## Set it up

Start Gidora with these settings. With Docker Compose, put them in a file named
`.env` next to `compose.yaml`, and keep that file private.

```bash
GIDORA_URL=https://gidora.example.com
GIDORA_SMTP_ADDR=smtp.example.com:587
GIDORA_SMTP_FROM="Gidora <gidora@example.com>"
GIDORA_SMTP_USERNAME=...
GIDORA_SMTP_PASSWORD=...
```

- `GIDORA_URL` is needed because emails link to your site.
- Leave out the username and password if the server needs no sign-in. Otherwise
  it must support the PLAIN method. Some providers need a separate app password.
- Port 465 uses TLS from the start. On other ports Gidora switches to TLS and
  sends nothing if the server can't. For a server on a private network without
  TLS, set `GIDORA_SMTP_TLS=off`. A password then only works on the same computer.

Restart Gidora. As an administrator, open **Account → People → Email** and send
yourself a test message. If it fails, the page shows what the server said.

## Sign in with OAuth

Some mail providers don't take a password, and ask for a token from a token
endpoint instead (OAuth 2.0, RFC 6749). Gidora then signs in with OAUTHBEARER
(RFC 7628), or with XOAUTH2 when the mail server offers only that. Set these in
place of the password:

```bash
GIDORA_SMTP_USERNAME=...
GIDORA_SMTP_OAUTH_TOKEN_URL=https://login.example.com/oauth/token
GIDORA_SMTP_OAUTH_CLIENT_ID=...
GIDORA_SMTP_OAUTH_CLIENT_SECRET=...
GIDORA_SMTP_OAUTH_SCOPES="send mail"
GIDORA_SMTP_OAUTH_REFRESH_TOKEN=...
```

- `GIDORA_SMTP_USERNAME` is still the mailbox. Leave `GIDORA_SMTP_PASSWORD` out:
  Gidora refuses to start when both it and the OAuth settings are there.
- Without `GIDORA_SMTP_OAUTH_REFRESH_TOKEN`, Gidora asks for a token with the
  client's ID and secret alone (the client credentials grant). With it, it asks
  with the refresh token that the mailbox's owner got once elsewhere.
- `GIDORA_SMTP_OAUTH_SCOPES` is optional: scopes to ask for, separated by spaces.
- The token endpoint must be an https address. Plain http works only on the same
  computer. A token is never sent to the mail server without TLS, except on the
  same computer, as for a password.
- The token is kept in memory only and renewed shortly before it ends. When the
  mail server refuses it, Gidora asks the endpoint once for a fresh token and
  tries that message's sign-in once more. When the endpoint can't be reached or
  refuses, emails wait and are tried again, and the log says why, without any
  secret. The test message shows an administrator what the endpoint or the mail
  server said.
- A provider that replaces the refresh token on every use only works with the
  client's ID and secret. Gidora keeps a new refresh token only for as long as
  the server runs, and logs once that the one in the environment is out of date:
  it cannot store it.
- The Email page says how Gidora signs in: not at all, with a password, or with
  OAuth.

OAUTHBEARER comes first when the server offers it. XOAUTH2 is in no RFC:
Google's and Microsoft's public developer documentation describe it.

## What it sends

- **Notifications** that nobody has read within a minute, in the language that
  the person last chose in Gidora. If the mail server doesn't work, Gidora keeps
  trying for a day.
- **A daily summary** instead, for people who choose it, at a time they choose. It has
  everything unread of the last day that they can still see, up to 50 events and
  the number of older ones. Without anything to say there is no email.
- **Password links**, when an administrator chooses **Send by email** after adding
  a person or resetting a password.
- **Links for a forgotten password**, when someone asks for one on the sign-in page. The
  link works once within an hour, and an account gets at most one such email in 5 minutes.
  Someone who only signs in through a provider gets a message that says so, without a link.
- **Invitations**, where passwords are turned off. Adding a person gives no password
  link there, because the account is all they need. The dialog offers **Send by email**
  instead. The email says who added them and has a button to the sign-in page. It has
  no secret, so it can be sent again: choose **Send invitation** beside the person on
  **Account → People**.

On their account page, people choose events, also for single projects, and when emails
arrive: at once or once a day, in which time zone, and quiet hours in which nothing is
sent. What waited comes as one summary when the quiet hours end. They can turn off all of
this email there, or with the link in every email, which also stops the summary.
Password links, also for a forgotten password, and invitations are always sent right away. The demo's made-up people
get no email.

The log has the reasons for failed emails. It can contain the mail server's
answer, which may include an address.

## The text of comments

An email about a comment says who wrote it, not what. Email leaves your server,
and a comment may not be meant for a mailbox. To turn the text on for the whole
server, open **Account → People → Email** as an administrator, choose **Put the text
of comments in emails** and save. You can do that before a mail server is set up.
Then an email about a new comment, or about a mention in one, has up to 2,000
characters of it, and a summary up to 200 for each comment. It is plain text. A
picture, or anything else that isn't text, becomes a short note.

The text is read when the email is written, and only for people who can still see
the issue and the comment then. An edit within the minute that an email waits is
what gets sent, and a deleted comment sends nothing.
