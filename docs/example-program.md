# Write a program for Gidora

[What changed](../examples/what-changed/what_changed.py) is a small program to read and to copy. People
sign in with Gidora, and a page shows changes to issues they can see as they happen. It is one
file of Python and needs nothing else. [Connect a program](oauth.md) has all the rules,
and this page explains how the example follows them.

## Run it

You need:

- Python 3.10 or later
- A Gidora with `GIDORA_URL` set, where you are a server administrator
- An HTTPS address for the program that Gidora can reach. Gidora never sends a program's webhooks to
  `127.0.0.1` or without HTTPS

These steps use `https://tracker.example.org` for Gidora and `https://changes.example.org` for the program.

1. In Gidora, open People, then **OAuth programs**, and add a program:
   - Return address: `https://changes.example.org/back`
   - Permissions: `read:jira-work`, `manage:jira-webhook` and `offline_access`
   - Confidential, because it runs on a server and can keep a secret
2. Copy the ID and the secret. The secret is shown once.
3. Let your proxy pass `https://changes.example.org` on to `127.0.0.1:8090`, and start the program:

   ```bash
   export GIDORA_URL=https://tracker.example.org
   export PUBLIC_URL=https://changes.example.org
   export CLIENT_ID=... CLIENT_SECRET=...
   python3 examples/what-changed/what_changed.py
   ```

4. Open `https://changes.example.org`, sign in, and allow what it asks for. Then change an issue in Gidora
   and reload the page.

**Without a proxy,** set `LISTEN`, such as to `0.0.0.0:8443`, and `TLS_CERT` and `TLS_KEY` to the files of a
certificate that Gidora's computer trusts.

**In your own network,** Gidora must be allowed to reach the program: list its network in
[`GIDORA_WEBHOOK_NETWORKS`](webhooks.md#networks).

## How signing in works

| Step | In the file | Why |
|---|---|---|
| 1. Read Gidora's addresses | `App.__init__` | They come from `/.well-known/oauth-authorization-server`. Stop if the issuer isn't the Gidora you expect |
| 2. Send the person to Gidora | `App.start` | `state` ties the answer to this browser. The verifier stays here, and only its hash goes along |
| 3. Take the answer | `App.finish` | Check `state` and `iss`, then exchange the code for tokens within a minute |
| 4. Call the API | `Connection.call` | The access token works for an hour, so it is renewed five minutes early |

A refresh token works once. When two threads use the same one, Gidora takes it for stolen and ends
the whole permission. That is why `Connection.call` renews behind a lock.

## How webhooks work

1. **Work out the key.** `Connection.subscribe` computes it from the access token and the webhook's address,
   before it registers the webhook. The first event can arrive before the answer does.
2. **Remove old webhooks.** Gidora remembers what someone allowed, and doesn't ask again. Webhooks from
   before a restart are still there, and all webhooks of one permission must have the same address.
3. **Check every request.** `Connection.receive` computes the signature from the exact bytes of the body and
   compares it before reading them.
4. **Expect repetitions.** An event can arrive twice, with the same `X-Atlassian-Webhook-Identifier`.
5. **Answer at once.** Slow work belongs in a queue. Gidora waits ten seconds.
6. **Renew the webhook.** It ends after 30 days, so `App.keep` renews it every day.

## Before you use it for real

The example keeps everything in memory, and shows changes to the browser that signed in last. A program
that people rely on also needs to:

- Store the tokens, the key and the identifiers it has seen, encrypted or where nobody else can read them.
  Save a new refresh token before using the access token that came with it.
- Read what it missed while it was off, with a search for issues that were `updated` since then.
- Remove what it stored about an issue when the person can no longer see it.

## If something doesn't work

| What you see | Likely reason |
|---|---|
| It stops with "GIDORA_URL is …, but Gidora says …" | Use exactly the address that Gidora has in its own `GIDORA_URL` |
| Gidora refuses before it asks for permission | `PUBLIC_URL` with `/back` differs from the registered return address, or `CLIENT_ID` is wrong |
| "That didn't work" after allowing | The program's output has the reason. A webhook is refused if its address isn't HTTPS, isn't on the host of the return address, or is in a network that Gidora may not reach |
| Signed in, but nothing arrives | Gidora can't reach the program, or doesn't trust its certificate. `GET /rest/api/3/webhook/failed` lists failed attempts |

CI runs this program against every version of Gidora, with
[`compat/example-program.sh`](../compat/example-program.sh).
