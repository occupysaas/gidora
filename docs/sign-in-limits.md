# Limits for sign-in attempts

After 10 wrong passwords for an account from one network address, Gidora refuses more for
up to 15 minutes. There are further limits for all accounts from one address and for one
account from all addresses, of 100 each. Nothing has to be turned on.

A browser in which someone has signed in before has its own limit, so nobody can
lock them out by trying passwords elsewhere. In a new browser they can wait, or set a new password with a link:
from **Forgot your password?** if [email](email.md) is set up, or from an administrator.

Asking for such links is limited too: 5 in 15 minutes for one address from one network
address, and 20 for all addresses from it.

Administrators see it in the administration log, under “Sign-in settings”, with the
account and the network address.

## Behind a proxy

Say which networks your proxies are in, or Gidora can't tell where people come from:

```
GIDORA_PROXIES=172.18.0.0/16
```

- Separate several with commas. A single address is `10.0.0.5/32`.
- The proxy must add the address that it got the request from to the end of
  `X-Forwarded-For`, or replace the header with it. Most do.
- List only your proxies. Whoever is in these networks can claim to be anywhere.
- Without the setting, only the limits for accounts apply. The server's log says so when it
  notices a proxy on a private network.

## For programs

The answer is 429, with the seconds to wait in `Retry-After`. Tokens that work are never
refused because of other attempts.
