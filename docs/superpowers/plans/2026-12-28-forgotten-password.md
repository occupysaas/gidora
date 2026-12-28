# L9 Forgotten password: plan

Design: [l9-forgotten-password.md](../../designs/l9-forgotten-password.md)

1. **Database.** `0105_password_requests.sql`: hash, account, time; an index by account.
2. **Server.** `internal/auth/forgotten.go`: `POST /rest/gidora/1/password/forgotten`, limits, sending
   after the answer. `setPassword` accepts these links too. Deactivating, a new address and turning
   passwords off delete them. `forgotten` in the answer of `/oidc`.
3. **Contract.** Overlay, types, OAuth scope (`closed`), list of operations without sign-in.
4. **Tests.** Same answer for all; a link works once and not after an hour; each kind of account;
   5 minutes; limits; a stranger can't end an invitation; what ends a link; two uses at once.
5. **Web.** `/forgotten-password`, link on the sign-in page, way back from an expired link, mock,
   browser tests with accessibility checks.
6. **Texts** in all 31 languages, translated by Opus and checked by Codex.
7. **Documents.** Email, limits, known gaps, changelog. An independent review of the security.

It stays unmerged until 1.0.0 is out.
