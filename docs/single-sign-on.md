# Single sign-on

Gidora can use identity providers that speak OpenID Connect. Passwords keep
working next to them until you [turn them off](#turn-passwords-off). Most servers need one
provider. There can be [several](#use-several-providers).

- **People need an account in Gidora first.** An administrator adds them in
  People, with the email address the provider has for them. Or
  [let a whole domain in](#give-accounts-to-a-domain).
- **The first sign-in links the two**, if the provider says the address is
  verified. After that only the link counts, so a changed address is no problem.
- **Signing out** ends the session in Gidora. It can also
  [lead to the provider](#sign-out-at-the-provider-too).

> [!WARNING]
> Gidora believes the provider about verified addresses. If it marks an address
> as verified without checking it, someone can enter an administrator's address
> there and get their account here. Some providers let administrators mark any
> address as verified, or do so for everyone coming from another directory.
> Check this before you connect one, especially if people can sign up themselves.

## Give accounts to a domain

In **People → Sign-in settings**, **Edit settings** lets an administrator list email domains such as
`example.com`. Someone with a verified address there then gets an account the
first time they sign in. It is a standard account without a project role, so
they see nothing until someone adds them to a project. Subdomains must be listed
separately. People who were deactivated stay out.

Taking a domain off the list doesn't change the accounts that exist. When someone
leaves your organization, deactivate them in People, which also ends their sessions and
API tokens. Or [let the provider do it](#let-the-provider-manage-accounts).

With [several providers](#use-several-providers), enter each domain for the providers that
you trust with its addresses. As soon as a domain is listed, no other provider can create
or link an account by an address there.

## Turn passwords off

In the same dialog. You must have signed in through a provider yourself, which
shows that it works. Sessions that began with a password end at once, and open
password links stop working. API tokens keep working.

With several providers, first ask people to link one on their account page. Someone with
only a password can otherwise come back only through the main provider, by their address.

If the provider fails later, whoever runs the server can turn passwords back on:

```bash
gidora allow-passwords                               # without a container
docker compose run --rm gidora allow-passwords       # with Docker Compose
```

People's old passwords work again. If no administrator has one, add one with
`gidora add-user -admin`.

## Take groups from the provider

In the same dialog, under **Groups from the provider**, an administrator can say which group at the provider fills which
group in Gidora. One can fill several, and several can fill one. Names must match
exactly, including capital letters. Each time someone signs in through the provider,
they join and leave these groups. Nobody can change by hand who is in them.
Members who were there before stay until they next sign in.

The provider must send the groups as a list of texts or one text. Gidora reads the claim
`groups`. Two more settings help if yours differs:

```bash
GIDORA_OIDC_GROUPS_CLAIM=realm_access.roles    # the claim's name
GIDORA_OIDC_SCOPES="groups"                    # more scopes to ask for, separated by spaces
```

A dot goes into a claim: this one reads `roles` inside `realm_access`. A claim whose own name
has dots, such as `https://example.org/teams`, needs nothing special, because the longest
name that exists wins.

Gidora looks in the ID token first. If the claim isn't there, it asks the provider's
userinfo endpoint, if it has one with HTTPS that answers in JSON.

If the claim is missing in both, or is something else, or the endpoint fails, people are
signed in and keep the groups they had. The log says `OpenID groups were not updated`, and
the sign-in settings show the last such problem for a week. Check that your provider
sends an **empty list** for someone without groups. If it leaves the claim out, they keep
the groups they had.

You can also list groups whose members are **server administrators**. From then on
each sign-in through the provider gives or takes these rights, even if someone got
them by hand. The last active administrator who can sign in keeps them.

> [!IMPORTANT]
> Unless the provider [sends its groups with SCIM](#groups-with-scim), Gidora notices a
> change there only when the person signs in again. While
> you use groups, sessions from the provider therefore end after 12 hours. Sessions that
> began with a password last longer, and API tokens keep working with the groups the person
> had. If someone must lose access now, deactivate the account in People. That ends
> their sessions and API tokens at once.

With several providers, choose there which one decides about groups and
administrators. At first it is the main one. Signing in through another one leaves both as
they are. So someone who left the deciding provider keeps their groups as long as they can
sign in another way: deactivate the account.

If you replace a provider with another one, or let another one decide, check the entries
first: its groups may have the same names and other members.

## Sign out at the provider too

On a computer that several people use, signing out of Gidora isn't enough: the provider
may still know the last person and let the next one in. Gidora can send people on to the
provider when they sign out:

```bash
GIDORA_OIDC_SIGN_OUT=true
```

It is off unless you set it, because signing out there can also end work in other apps.

- The provider must name an `end_session_endpoint` with HTTPS in its discovery document.
- Allow the return address there. It is your Gidora's address followed by
  `/rest/gidora/1/oidc/signed-out`, the same for each provider.
- The provider asks people if they want to sign out there. Whoever closes that page stays
  signed in at the provider, but not in Gidora.
- Only people who signed in through this provider go there.

Signing out of Gidora always works, and comes first. If Gidora can't find the provider's
address, it ends there and the log says `Signed out of Gidora only`. If the provider
fails later, the browser shows an error, and people are signed out of Gidora only.

## Let the provider manage accounts

With SCIM 2.0, a provider can add people here, change their names and addresses, and
deactivate them. Deactivating ends their sessions, API tokens and password links at once.
What they wrote stays.

1. If you have several providers, or let people sign up at yours, first
   [list your own domains](#give-accounts-to-a-domain) for the providers you trust with them.
2. In **People → Sign-in settings**, under **Accounts from the provider**, create an access
   token. It is shown once and doesn't expire.
3. At the provider, enter the token and the address shown there, such as
   `https://gidora.example.com/rest/gidora/1/scim/v2`. The provider must send the token as
   `Authorization: Bearer …`.
4. Let the provider send `userName` or `emails` with the address that people sign in with,
   and `externalId` with an ID that never changes.
5. Try it with one person. The page shows when the provider last called and its last problem.

To replace the token, choose if the old one works for another 24 hours. If someone else
may have it, end it at once.

**Which accounts the provider gets.** It manages those that it creates. If an address has
an account here already, creating the person takes that account over, but only if:

- it is active,
- it has no link to another provider, and
- it has no password and no administrator rights, or the provider is the main one.

Otherwise the provider gets the error 409, and Gidora's log says which account and why.

**The first sign-in** still needs an address that the provider has verified. Only the
provider that manages an account can link it by its address.

**Coming and going.** People shows who manages an account. An administrator can deactivate
it too, and the provider can't undo that. To let someone back in whom the provider
deactivated, choose **Manage in Gidora** and then **Reactivate**. Someone deleted at the
provider comes back with the same address and `externalId`. If a new person gets the address
of someone who left, change the old account's address at the provider before you delete it
there.

The last administrator who can sign in can't be deactivated this way. When an address
changes, scripts must use the new one with their API tokens.

Removing the token leaves all accounts as they are. **From then on nobody is deactivated by
the provider**, so watch for that yourself.

### Groups with SCIM

The provider can also send its groups. Changes then count at once, without a new sign-in.

1. Create the token, and let the provider send its groups and their members.
2. Then choose **With SCIM, as soon as they change** in the sign-in settings, and enter the
   groups as [above](#take-groups-from-the-provider).

This order matters: a group here gets exactly the members of the provider's group, and
everyone else leaves it. As long as the provider hasn't sent a group with that name, nothing
changes. The same goes for groups of server administrators, but administrators whom the
provider doesn't manage keep their rights. Only people whom the provider manages can be in
its groups, and groups inside groups aren't supported.

Signing in then no longer changes groups. Sessions still end after 12 hours.

### authentik

We [test SCIM with authentik](designs/l10-scim-provider.md) 2026.11. zeroauthy can only receive
SCIM, not send it. In authentik's admin interface:

1. Create a group for those who may use Gidora, such as `Gidora`, and add them.
2. Set up signing in with an application and an *OAuth2/OpenID* provider. authentik calls no address
   verified, so nobody could sign in for the first time. If only administrators can set
   addresses there, add a scope mapping for the scope `email` and use it in the provider
   instead of the default one:

   ```python
   return {"email": request.user.email, "email_verified": True}
   ```

3. Create a provider of the type *SCIM* with the address and the token from Gidora. As group
   filter, choose the groups that Gidora should get. Without one it gets all of them.
4. Edit the application, and add the SCIM provider under *Backchannel Providers*.
5. Bind the application to the group from step 1. Without that, everyone in authentik gets an
   account in Gidora.

> [!WARNING]
> Taking someone out of the group from step 1 doesn't end their access at once. authentik
> only notices when it compares everyone, which it does each hour. Someone who already had an
> account there and joins the group waits as long. Saving the SCIM provider again starts a
> comparison at once. To shut someone out, deactivate them in authentik. That arrives within seconds.

## Use several providers

The settings `GIDORA_OIDC_*` describe the main provider. List the others with an ID that
you choose, such as `partners`, in small letters and digits. Each has the same settings,
with its ID in capitals in the name:

```bash
GIDORA_OIDC_PROVIDERS="partners"    # several IDs are separated by spaces or commas
GIDORA_OIDC_PARTNERS_ISSUER=https://login.example.org
GIDORA_OIDC_PARTNERS_CLIENT_ID=...
GIDORA_OIDC_PARTNERS_CLIENT_SECRET=...
GIDORA_OIDC_PARTNERS_NAME="Partners"
```

Register the callback address with the ID at the end there, such as
`https://gidora.example.com/rest/gidora/1/oidc/callback/partners`. The main provider keeps
its address without an ID. The sign-in page shows the main provider first, then the others
as listed. Two providers can't have the same issuer.

With Docker Compose, put these into `compose.override.yaml` next to `compose.yaml`, and
the secret into `.env`:

```yaml
services:
  gidora:
    environment:
      GIDORA_OIDC_PROVIDERS: partners
      GIDORA_OIDC_PARTNERS_ISSUER: https://login.example.org
      GIDORA_OIDC_PARTNERS_CLIENT_ID: gidora
      GIDORA_OIDC_PARTNERS_CLIENT_SECRET: ${PARTNERS_CLIENT_SECRET}
      GIDORA_OIDC_PARTNERS_NAME: Partners
```

Keep an ID for the same provider: domains and groups in the sign-in settings refer to it.
You can change the name at any time.

**People add a provider on their account page**, where they also see and remove their links.
Only the main provider links an account that has a password by its email address. No
provider does so for an account that has a link already, and only the main one for
administrators. Otherwise anyone whom the other provider lets claim an address could take
the account over.

An invited account without a password belongs to the first provider that verifies its
address. To prevent that for your own domain, [list it](#give-accounts-to-a-domain) for the
providers that may.

If you remove a provider, its links stay but don't work. They work again if you set it up
again with the same issuer. Sessions that began there go on until they end.

## Set up zeroauthy

CI checks this with [zeroauthy](https://github.com/occupysaas/zeroauthy) 1.0.0.

1. In its console, open your tenant and create an application of the type
   **Regular web app**.
2. In its settings, add your Gidora's address followed by
   `/rest/gidora/1/oidc/callback` to **Allowed callback URLs**, such as
   `https://gidora.example.com/rest/gidora/1/oidc/callback`.
   To [sign out there too](#sign-out-at-the-provider-too), add your Gidora's address followed
   by `/rest/gidora/1/oidc/signed-out` to **Allowed logout URLs**.
3. Under **Connections**, turn on the ones people may sign in with.
4. Start Gidora with these settings. The client ID and secret are in the
   application's settings.

   ```bash
   GIDORA_URL=https://gidora.example.com
   GIDORA_OIDC_ISSUER=https://login.example.com/
   GIDORA_OIDC_CLIENT_ID=...
   GIDORA_OIDC_CLIENT_SECRET=...
   GIDORA_OIDC_NAME="Example Inc."
   ```

   The issuer is the tenant's domain and **ends with a slash**.
   `GIDORA_OIDC_NAME` is for the button, “Sign in with Example Inc.”

For [groups](#take-groups-from-the-provider), add an Action to the **post-login** trigger
that puts them into the ID token, for example the names of someone's roles. zeroauthy
drops a claim that is just called `groups`, so give it a URL as its name:

```js
exports.onExecutePostLogin = async (event, api) => {
  api.idToken.setCustomClaim('https://gidora.example.com/groups', event.authorization?.roles ?? [])
}
```

Then start Gidora with `GIDORA_OIDC_GROUPS_CLAIM=https://gidora.example.com/groups`.

With Docker Compose, put the settings in a file named `.env` next to
`compose.yaml`. Keep that file private: it has the secret.

## Other providers

Others should work but aren't tested. They need:

- OpenID Connect Discovery, at the issuer plus `/.well-known/openid-configuration`.
- The authorization code flow with PKCE (S256), and the callback address above.
- ID tokens signed with an RSA, ECDSA or Ed25519 key, not with the client secret.
- The claims `email` and `email_verified` in the ID token, the second as `true`
  and not as text. Without them nobody can link their account.
- HTTPS, except on the same computer.

`GIDORA_OIDC_ISSUER` must be exactly the `issuer` in the discovery document,
including a slash at the end or its absence. Leave `GIDORA_OIDC_CLIENT_SECRET`
empty if the provider treats Gidora as a public client.

## A provider with its own certificate authority

Gidora trusts the certificate authorities of its system. If your provider's
certificate comes from another one, add that authority. There is no setting to
skip the check.

- **Docker Compose:** the image reads every file in `/etc/ssl/certs`. Save the
  authority's certificate as `provider-ca.pem`, readable by everyone, and create
  `compose.override.yaml` next to `compose.yaml`:

  ```yaml
  services:
    gidora:
      volumes: ["./provider-ca.pem:/etc/ssl/certs/provider-ca.pem:ro"]
  ```

- **Without a container, on Linux:** add it to the system's authorities, or
  start Gidora with `SSL_CERT_FILE=/path/to/provider-ca.pem`, which it then reads
  instead of the system's usual file.

Restart Gidora afterwards.

## If it doesn't work

The sign-in page says what went wrong in general. Gidora's log has the reason,
after `OpenID sign-in failed`.

| Reason | Check |
| --- | --- |
| `discovery` | Can Gidora's computer or container reach the issuer, and does it trust the certificate? Is the issuer exactly right? In a container, `localhost` is the container itself |
| `authorization` | The provider refused, or the person cancelled |
| `code exchange` | The client secret and the callback address |
| `ID token` | The issuer, the client ID, and the clocks of both computers |
| `unverified` | The address isn't verified at the provider |
| `no-account` | Nobody in Gidora has this address, or its domain is listed for other providers only |
| `the account has another way to sign in …` | The person must sign in as usual and add the provider on the account page. If their ID at the provider changed, an administrator can remove the link in People. If another provider manages the account, only that one links it by its address |
| `answer from another provider` | The callback address of each provider, which ends with its ID |
| `response issuer` | The provider named another issuer than the one in the settings |
| `missing cookie` or `unknown or expired attempt` | People must open Gidora at the address in `GIDORA_URL`, and finish within ten minutes |
