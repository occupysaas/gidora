# Connect a program to Gidora

[Write a program](example-program.md) explains a small one that works, step by step.

In People, open **OAuth programs** as a server administrator. Add the name,
a description, the full return addresses and the permissions the program
may request. Use HTTPS. A native program can use HTTP on 127.0.0.1 or
[::1] with a port chosen when it starts. Keep the path and query identical.

Choose confidential only for a program that can protect a secret on a
server. Copy its secret when shown. When renewing it, choose whether the
old secret stops immediately or works for another 24 hours. Editing, disabling or deleting the registration ends all
access. A person can also revoke access from Account.

## Ask for access

These examples use a public program and made-up values. Read the endpoints
from the expected server and check its issuer.

```sh
site=https://tracker.example.org
client=example-program
back=https://reports.example.org/back
curl "$site/.well-known/oauth-authorization-server"
```

Generate a fresh random verifier and state for each attempt and keep both
in the initiating session. Use between 43 and 128 unreserved characters for
the verifier. The challenge is its SHA-256 digest in unpadded base64url.
Open the following address in the person's browser, substituting the
program ID, challenge and state. Encode each query value separately.

```text
https://tracker.example.org/oauth/authorize?client_id=example-program&response_type=code&redirect_uri=https%3A%2F%2Freports.example.org%2Fback&scope=read%3Ajira-work%20offline_access&state=EXAMPLE_STATE&code_challenge_method=S256&code_challenge=EXAMPLE_CHALLENGE
```

Check the returned state and iss against the saved state and expected
issuer. Stop on error. Exchange the code once within one minute. For a
confidential program, add HTTP Basic authentication with its client ID
and secret to each token and revocation request.

```sh
curl "$site/oauth/token" -d grant_type=authorization_code \
  -d client_id="$client" --data-urlencode redirect_uri="$back" \
  -d code=EXAMPLE_CODE -d code_verifier=EXAMPLE_VERIFIER

curl -H 'Authorization: Bearer EXAMPLE_ACCESS_TOKEN' "$site/rest/api/3/issue/DEMO-1"

curl "$site/oauth/token" -d grant_type=refresh_token \
  -d client_id="$client" -d refresh_token=EXAMPLE_REFRESH_TOKEN

curl "$site/oauth/revoke" -d client_id="$client" -d token=EXAMPLE_NEW_REFRESH_TOKEN
```

Access lasts an hour. Request offline_access for a refresh token. Save the
new refresh token atomically and serialize renewals. If the reply is lost,
start authorization again. Reusing a spent code or an old refresh token
can revoke the entire grant. Revoking either token ends the grant too.
After 90 idle days the person must authorize again.

## An account of its own

A build server or a script that runs at night shouldn't depend on a person's access. Check **Give the
program an account of its own** when you add or edit a confidential program. It needs no return address then.
Next, add its account to projects or groups as you add a person. Without a role it sees only what everyone
sees. It can't sign in to the web app, become a server administrator or get email.

```sh
curl "$site/oauth/token" -u "$client:$secret" -d grant_type=client_credentials
```

The answer has an `access_token` for an hour and no refresh token. Ask again when it ends. Leave out `scope` to get all
permissions of the program, or name fewer. Changes carry the program's name.

To replace the secret without a break, renew it with **Keep the old secret working for 24 hours** and change it
where the program runs. After a leak, renew it without that choice.

Turning the program off ends its access and deactivates the account. Deleting it leaves the account deactivated,
because issues can name it.

## Choose permissions

Ask for the smallest set that works. Read and write are separate.
The person, or the program's own account, must still have permission for each operation.

| Scope | Use |
| --- | --- |
| read:jira-work | Read issues, files, boards, filters and reports |
| write:jira-work | Change work, including deleting issues or files |
| read:jira-user | Look up people and groups, including the current user |
| manage:jira-project | Change projects, versions and components |
| manage:jira-configuration | Manage configuration, permissions and project creation or deletion |
| manage:jira-webhook | Manage webhooks, including delivery to other sites |
| send:gidora-development | [Send commits, builds and deployments](development.md), and read or delete what this program sent |
| send:gidora-cards | [Show a card](#show-a-card-on-an-issue) on issues, and change or remove it |
| offline_access | Renew access without another browser visit |

See the [operation table](../internal/auth/oauth_scopes.go) for exact
requirements. A closed operation cannot use a program's delegated identity.

## Show a card on an issue

A program can show one small card on an issue, for example whether an invoice is paid. It needs `send:gidora-cards`, and its
account must see the issue. Everyone who sees the issue sees the card, so send only what all of them may read.

```sh
curl -X PUT "$site/rest/gidora/1/issue/DEMO-1/card" -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' -d '{
    "title": "Invoice 4711", "state": "attention", "url": "https://books.example.org/4711",
    "lines": [{"name": "Amount", "value": "120 €"}, {"name": "Due", "value": "31 December"}]
  }'
```

Only `title` is required. `state` is `good`, `inProgress`, `attention` or `problem`. There can be ten lines. All of it is plain
text. Sending again replaces the card, `GET` returns it and `DELETE` removes it. The card doesn't change
the issue's history or update time, and nobody is notified. It stays while the program is turned off, and goes when the program
is deleted.

## Program webhooks

Ask for both `read:jira-work` and `manage:jira-webhook`. Send the access
token as a Bearer token on every call. For example, a program registered
with `https://reports.example.org/back` can POST this to
`/rest/api/3/webhook`.

```json
{
  "url": "https://reports.example.org/events",
  "webhooks": [
    {"events": ["jira:issue_updated"], "jqlFilter": "project = DEMO", "fieldIdsFilter": ["summary"]},
    {"events": ["issue_property_set"], "jqlFilter": "", "issuePropertyKeysFilter": ["build"]}
  ]
}
```

Read each entry of `webhookRegistrationResult` for its `createdWebhookId`
or `errors`. Use one HTTPS URL per grant on a registered HTTPS origin.
Loopback addresses are excluded. The [network rules](webhooks.md) apply.
Each person can allow five webhooks per program, with 100 across the program.

GET the same path to list them. PUT `{"webhookIds":[42]}` to
`/rest/api/3/webhook/refresh` before expiry to get another 30 days. DELETE
with the same body at `/rest/api/3/webhook` to remove them. Access token
renewal leaves subscriptions and signing keys in place. So does signing in again
with permissions that the person has already given, which a confidential program
gets without another question. Delete old subscriptions before using a new address. Withdrawing access
ends them immediately. A request already sent may arrive.

For each registration, compute HMAC-SHA256 with the access token itself
(without the Bearer prefix) as key. The message is `gidora-webhook-v1`,
one line feed and the exact webhook URL in UTF-8. Keep the lowercase hex
result as the signing key. Give only that key to the receiver. Compare
`X-Hub-Signature` in constant time with `sha256=` followed by the lowercase
hex HMAC-SHA256 of the raw request body using the **text** of that key.
Keep the keys for all current registrations and deduplicate on
`X-Atlassian-Webhook-Identifier`.

Use issue, comment and sprint events from the [webhook guide](webhooks.md)
or `issue_property_set` and `issue_property_deleted` for single writes.
Field IDs match issue updates. Property keys match property events.
An empty JQL string matches all issues. Compare project, key, type, status,
priority, assignee, reporter or parent to literals with `=`, `!=`, `IN` or
`NOT IN`. Combine with AND or OR. Sprint events ignore these filters.

Only current, visible work is sent. Restricted issue and limited comment
deletions are silent. Other deletions identify the removed item without
its text. GET `/rest/api/3/webhook/failed?maxResults=20` and follow `next`
for failed attempts. Bodies are rebuilt with current data and permissions.
