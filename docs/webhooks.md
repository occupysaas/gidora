# Webhooks

Gidora can tell other systems when something changes, such as a chat, a build server or a
script of your own. It sends each event as JSON to an address that you choose.

A program that people sign in to can [register its own](example-program.md). Everything below is about
those of the whole site.

Only server administrators manage webhooks: on the page **Webhooks**, which is linked from People, or
with the API and an access token from their account page.

> **What a webhook sends is what its owner can see, and administrators see everything outside
> the trash.** That includes private projects, issues with a security level and comments that only
> some people can read. Such a comment has `visibility` in its body. Limit the webhook to projects
> with JQL, and send only to systems that may know this.

## Set one up

On the page, choose **Add webhook**. Gidora can make a random secret and shows it once. **Send test**
says whether the receiver answers. The same with the API:

```bash
curl -u you@example.com:TOKEN https://gidora.example.com/rest/gidora/1/webhook \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Build server",
    "url": "https://build.example.com/hooks/gidora",
    "events": ["jira:issue_created", "jira:issue_updated"],
    "jql": "project = DEMO",
    "secret": "a long random text"
  }'
```

The answer has the `id`. Then try it: this sends the made-up event `gidora:test` and says which
status came back, or why nothing did.

```bash
curl -u you@example.com:TOKEN -X POST https://gidora.example.com/rest/gidora/1/webhook/1/test
```

| Problem | Meaning |
|---|---|
| `address` | The name doesn't exist, or its address isn't allowed: see [networks](#networks). |
| `certificate` | The certificate isn't valid for this name. |
| `timeout` | No answer within five seconds. |
| `connection` | Nothing accepts the connection, or it broke. |

`GET` lists webhooks, `PUT` with only what changes changes one, and `DELETE` removes one with
everything that still waits. `"active": false` turns it off. There can be 50.

## Events

| About | Events |
|---|---|
| Issues | `jira:issue_created`, `jira:issue_updated`, `jira:issue_deleted` |
| Comments | `comment_created`, `comment_updated`, `comment_deleted` |
| Work log | `worklog_created`, `worklog_updated`, `worklog_deleted` |
| Files | `attachment_created`, `attachment_deleted` |
| Sprints | `sprint_created`, `sprint_updated`, `sprint_started`, `sprint_closed`, `sprint_deleted` |
| Projects | `project_created`, `project_updated`, `project_soft_deleted` (to the trash), `project_restored_deleted`, `project_archived`, `project_restored_archived`, `project_deleted` (for good) |

The body has `webhookEvent`, `timestamp` in milliseconds, `user` who did it, and what it is about:

```json
{
  "timestamp": 1798339566376,
  "webhookEvent": "jira:issue_updated",
  "user": { "accountId": "…", "displayName": "Mei Tanaka" },
  "issue": { "id": "10026", "key": "DEMO-1", "fields": { "summary": "New title" } },
  "changelog": { "id": "10016", "items": [{ "field": "summary", "fromString": "Old title", "toString": "New title" }] }
}
```

`issue`, `comment` and `attachment` look as in the API's own answers, as they are **when the event is
sent**, not when it happened. The `changelog` says what changed. A link between issues sends
`jira:issue_updated` for both, with the field `Link`. Something that was deleted
looks as it last did. Links in it start with `GIDORA_URL`, so set that.

### JQL

`jql` limits events about issues, comments, work logs and files. Those about sprints and projects always
arrive. The issue has to match after the change: with `status = "To Do"` you never hear that
an issue left To Do. Name the project or type instead, and look at the changelog.

## Check the signature

With a `secret` of 16 to 255 characters, each request has the header `X-Hub-Signature`. Compute it
yourself from the exact bytes of the body, before parsing them, and refuse what differs:

```text
expected = "sha256=" + hex(hmac_sha256(key = secret, message = body))
if not equal_in_constant_time(expected, header["X-Hub-Signature"]):
    answer 401
```

No answer of the API contains the secret. To replace it, send a new one with `PUT`. An address
can contain a secret too. Other administrators see it, the log doesn't.

## Order and repetition

- Answer with 2xx within ten seconds, and do slow work afterwards. Redirects aren't followed.
- Without an answer, and after 408, 409, 425, 429 or 5xx, Gidora tries again: eight times in about a
  day. `Retry-After` can make a pause longer, up to six hours. After any other answer the event is
  given up.
- **An event can arrive twice**, such as when your answer got lost. `X-Atlassian-Webhook-Identifier`
  is the same in every try, so remember it. `X-Atlassian-Webhook-Retry` counts the repetitions.
- Events about one issue, sprint or project arrive in order, and later ones wait for an earlier one that
  is tried again. Between different issues there is no order.
- Events wait at most two days, and at most 10,000 for each webhook.

`state` says how a webhook is doing, `lastTry` what came of the last try, `waiting` how many events
are queued and `lost` how many were given up.

| State | Meaning |
|---|---|
| `on` | It works. |
| `failing` | Nothing arrived since `failingSince`. Gidora keeps trying. |
| `off` | An administrator turned it off. |
| `unreachable` | Gidora turned it off after three days and at least eight tries without a success. |
| `invalidQuery` | Gidora turned it off because the JQL no longer works. `queryProblem` says why. |
| `ownerLost` | The owner is no longer an active administrator. Send `{"takeOver": true}` to become the owner. |

Once the cause is gone, `{"active": true}` turns a webhook on again. What happened in between isn't sent.

## Past deliveries

The page of a webhook lists its last 100 tries of the past seven days: the event, what it was about, when
it was sent, how long it took and the status or problem. Neither what was sent nor what the receiver
wrote is kept. The test isn't listed.

**Send again** puts an event back into the queue. It is written again, with what the owner can see now,
and keeps its identifier and `timestamp`. It arrives after newer events of the same issue. What was
deleted can't be sent again.

With the API, `GET /rest/gidora/1/webhook/1/deliveries` lists them, with `startAt` and `maxResults`, and
`POST /rest/gidora/1/webhook/1/deliveries/{id}/send` sends one again. A 409 says why it can't, with one of the
keys `waiting`, `off`, `owner`, `jql` or `gone` in `errors`.

## What isn't sent

- Changes to many issues at once, such as completing a sprint, deleting a status or an import
- Email addresses and time zones of people
- What was deleted, or moved to the trash, before its turn. Then only that is sent.
- Watching, and changes to settings, workflows, boards and people

## Networks

Gidora connects only to public addresses with HTTPS, and always checks certificates. To reach your own
network, list it when starting Gidora:

```bash
GIDORA_WEBHOOK_NETWORKS=10.20.0.0/16,fd00:1::/64
```

Listed networks also work with plain `http`. List as little as possible, because every
administrator can then send requests there. Link-local addresses and the metadata services of cloud
providers stay closed, even with `0.0.0.0/0`, unless you list a network that lies within theirs.

A proxy for outgoing requests isn't used. The server needs a direct way out.
