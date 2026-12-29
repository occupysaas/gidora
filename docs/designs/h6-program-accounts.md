# H6: Programs with an account of their own

[Issue 345](https://github.com/occupysaas/gidora/issues/345)

## Why

A build server could only work through a person. When that person left, it stopped, and until then
their name stood on everything it did. It also had to keep a refresh token that changes with every use,
which few CI systems can do. The [study of apps](h5-app-study.md) put this first.

## Decisions

**An option of a registered program.** An administrator checks "Give the program an account of its own" for a
confidential program, new or existing. A public program can't have one, since it can't keep a secret. The program
asks `/oauth/token` with `grant_type=client_credentials` (RFC 6749, 4.4) and gets access for an hour. There is
no refresh token, because it can simply ask again. The permissions of the registration limit it as
they limit access given by people. The same program can do both.

**An ordinary account, without a way in for people.** It is a row among the accounts, so roles, groups,
permission schemes, issue security and history need nothing new. It starts without any roles, and an
administrator adds it to projects and groups. Like everyone, it belongs to the group of all accounts. It has:

- **No email address.** The API leaves it out and gives the published account type `app`.
- **No session, password, password link, API token or link to a sign-in provider.** The web app is closed to it.
- **No administrator rights.** The database refuses it. A secret on a build server shouldn't open the whole site,
  and the rule that one administrator remains must count people. Whoever needs that uses a person's access.

**It can be an assignee, but isn't offered for mentions.** Assigning work to a program is useful, and the
permission "assignable user" already decides about it. A mention only sends a message. A program gets no
messages, neither in the app nor by email, and doesn't start to watch the issues that it changes. It has
[webhooks](../oauth.md#program-webhooks) for that.

**Replacing a secret without a break.** When renewing, the administrator can let the old secret work for another
24 hours. That is enough to change it in several places, and it ends by itself. Without the choice the old
one ends at once, as before, which is right when it leaked. Renewing again during that time ends the oldest one. This
works for every confidential program.

**The program decides about its account.** Its name and whether it is active follow the registration, and People
shows it with a link there. A new name or address doesn't interrupt its access or webhooks. If the program loses
a permission, tokens that have it end.

**The account stays when the program is deleted,** turned off, because issues and their history name it. For the same reason
the option can't be taken back. Turn the program off instead.

**Up to 1,000 tokens at one time,** not 100 as for a person's grant, because each job of a build server may ask for one.

## Left out

- Signed statements instead of a secret, and dynamic registration.
- Making a program the actor of an automation rule.
- Marking programs beside their names on issues. People see the name that the administrator chose.
