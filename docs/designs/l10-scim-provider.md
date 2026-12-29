# L10: Try SCIM with a real provider

[Issue 351](https://github.com/occupysaas/gidora/issues/351) · [Guide](../single-sign-on.md#authentik)

## Why

The tests of [L7](l7-deactivate-from-provider.md) send what we expect a provider to send. A real
one can do something else.

## Decisions

**authentik.** zeroauthy only receives SCIM: its connections take people from elsewhere, and it
sends them nowhere. authentik has a sender built in, runs in containers beside our
PostgreSQL, and its part for SCIM with a token is free. Keycloak needs a
third-party extension for this. We only run authentik as it is, as a partner in a test, and take nothing from it.

**A job of its own.** [compat/authentik.sh](../../compat/authentik.sh) sets up authentik through its
API as the guide says, then changes people and groups there and looks at Gidora. The job runs when the SCIM
code or the check changes, and for every release. The image is pinned by digest.
Setting up its database takes authentik more than a minute, which is why the sign-in
check doesn't do both.

**No time is measured.** Each step waits up to a minute for its result.

## What we found

Version 2026.11.1, on 2026-12-28. Nothing in Gidora had to change:

| In authentik | What it sends |
| --- | --- |
| A person is created or changed | `POST`, then `PUT` with the whole person. `userName` is the user name, and the address is in `emails` with the type `other`. |
| Someone is deactivated or activated | `PUT` with `active` |
| A group is created | `POST` without members, then `PATCH` for them |
| Someone joins or leaves a group | `PATCH` that adds to `members`, or removes `members[value eq "…"]` |
| A group gets another name | `PATCH` without a path |
| Someone or a group is deleted | `DELETE` |

Two things surprise, so the guide warns about them:

- **Who may no longer use the application stays active for up to an hour.** Joining or leaving the
  group that the application is for sends nothing. authentik only notices when it compares
  everyone, each hour and when the provider is saved. In a trial without saving, leaving took half
  a minute, and joining hadn't arrived after three minutes.
- **No address counts as verified** unless a mapping says so. Then nobody can sign in for the first time.

## Left for later

Signing in through authentik in a browser. The guide's steps for that follow its
settings, but the check covers only SCIM.
