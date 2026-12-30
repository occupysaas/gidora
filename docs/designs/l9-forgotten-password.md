# L9: Let people reset a forgotten password

[Issue 343](https://github.com/occupysaas/gidora/issues/343) · [Limits](../sign-in-limits.md)

## Why

Only an administrator can send a link to set a password. Whoever forgets theirs has to
find one, and the only administrator of a small server can't.

## Decisions

**The answer never says whether an account exists.** Asking for a link answers 204 for
every address. Looking for the account and sending the email happen after the answer, so
the time it takes says nothing either. The page says that an email comes *if* an account
uses the address.

**The link works once, within an hour.** Links from administrators last 7 days, because
people get them unasked. This one is asked for by someone who is waiting for it.

**These links are kept apart from those of administrators**, in `password_requests`, with
only a hash of each. Otherwise a stranger who types someone's address could cancel their
invitation. A new link doesn't end the one before, for the same reason: a stranger could
keep cancelling the link that someone is about to use. Setting a password ends all of them.

**One email for an account in 5 minutes.** More requests get the same answer and send
nothing, so nobody can fill a mailbox. If the mail server refused the message, the next
request counts again at once.

**Requests are limited like wrong passwords**, in the same table and 15 minutes: 20 for all
addresses from one network, 5 for one address from one network, then 429. The network counts
first, so that one that is full can't fill the table with new addresses. If a proxy
hides the network, the 5 count for the address alone. Known and unknown addresses count alike.

**What someone gets depends on their account:**

| Account | Email |
|---|---|
| Has a password, also with a provider | The link |
| Invited, has no password yet | The link. An invitation that ran out no longer needs an administrator |
| Only signs in through a provider, or is managed by one | No link, but a message that says so, with a button to the sign-in page |
| Deactivated, or doesn't exist | Nothing |

A link for the third kind would be a way around the provider, for example around its
second factor, or for someone who still has the mailbox but whom the provider keeps out.

**A link stops working** when the account is deactivated, a provider changes its address,
or passwords are turned off.

**The page offers it only if it can work:** with a mail server and with passwords turned on.
`GET /rest/gidora/1/oidc`, which the sign-in page reads already, has `forgotten` for this.
A link that has expired leads to the same page.

**The address in the link is `GIDORA_URL`**, never what the request claims. Email can't be
set up without it.

## Not chosen

- A question or a code instead of a link: weaker, or no easier.
- Keeping requests until the mail server works again: a link that arrives hours later is of
  no use, and asking again takes seconds. The log has the reason.
- An email when a password was changed: useful, but for every way to change it, and so its
  own item.

## Limits

- Whoever can read someone's mailbox can take over their account, as on most sites. Use a
  provider with a second factor where that matters, and turn passwords off.
- Up to 100 emails wait at a time on each server. Beyond that requests are dropped
  without counting for anyone, and the log says so.
- If a proxy hides the network, only the count for each address is left, as for signing in.
  Set `GIDORA_PROXIES`.
