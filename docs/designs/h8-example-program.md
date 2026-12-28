# H8: An example program and a guide

[Issue 347](https://github.com/occupysaas/gidora/issues/347) · [Guide](../example-program.md)

## Why

[Connect a program](../oauth.md) lists every rule, but nobody can run it. Someone who writes
their first program needs one that works, small enough to read in one sitting.

## Decisions

**It shows what changed.** People sign in with Gidora, and a page lists changes to issues they can
see as they arrive. This needs both halves, OAuth and webhooks, and nothing else.

**Python, with only its standard library.** It has an HTTP server, HMAC and TLS, runs without a build
and reads well for people who write another language. Go would need as little, but fewer
people read it. JavaScript has no advantage here.

**One file, `examples/what-changed/what_changed.py`.** It is meant to be read and copied, not installed.

**It keeps everything in memory.** After a restart people connect again. Gidora remembers what they
allowed and doesn't ask twice, but the webhooks from before are still there with an address nobody knows any
more, so the program removes them first. The guide says what a real program must store.

**The browser that signed in last gets the changes.** One permission has one webhook address, and
the program doesn't know that two browsers belong to the same person. Sharing a list would need
accounts, which is more than an example should have.

**Each connection gets its own webhook address.** The address says which key to check, so a
request with a wrong signature never reaches another person's list.

**The key is known before the webhook is registered,** because the first event can arrive before
the answer to the registration.

**CI runs the real thing.** `compat/example-program.sh` starts Gidora and the example, gives permission as
a person would, changes an issue and waits for it to appear. Gidora refuses loopback addresses
and plain HTTP for these webhooks, so the check uses the computer's own address and a certificate made for
the run. It is part of the job `clients`, which also runs for every release.

## Approaches

| Approach | Why not |
|---|---|
| Two examples, one for each half | They would never show how a key follows from a token, which is the hard part |
| Webhooks set up by an administrator | Simpler, but the guide to webhooks covers it, and it sends what the administrator sees |
| Relax the rules for loopback | A rule that protects servers shouldn't bend for an example |

## Not included

A database, several copies at once, and a library for programs.
