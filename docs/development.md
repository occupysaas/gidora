# Commits, builds and deployments on issues

A code host or build server can send what it did for an issue. The issue page then
shows pull requests, branches, commits, the last build of each pipeline and the
last deployment to each environment, with links to them. Gidora never contacts
the other system.

> **Everyone who can see the issue sees what was sent**, also when it comes from a private
> repository. Send titles and names that all of them may read. Gidora doesn't keep email addresses.

## Set it up

1. A server administrator registers a confidential program as in [Connect a program](oauth.md), gives it
   [an account of its own](oauth.md#an-account-of-its-own) and allows **Send development information**
   (`send:gidora-development`).
2. The administrator adds the program's account to the projects. The program can link only issues that this
   account can see, so a role that may only look is enough.
3. Keep the client ID and the secret where your CI keeps its secrets.

A personal access token doesn't work here: the data belongs to a program. It can read and delete only
what it sent itself. If the program is turned off, what it sent stays.
Deleting the program deletes it too.

## Get a token

A job asks for a token when it needs one. The token works for an hour. This needs `curl` and `jq`, and `$CLIENT_ID` and
`$CLIENT_SECRET` from the secrets of your CI.

```sh
token=$(curl -fsS https://tracker.example.org/oauth/token -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=client_credentials | jq -er .access_token)
```

Every job that can read the secret can use the program's access, so don't give it to jobs that run code of strangers.

A program can also send for a person who agreed, as in [Ask for access](oauth.md#ask-for-access). Then it links
only what that person sees, and it has to save a new refresh token after each renewal.

## Send a build

A step at the end of a job. `$BRANCH`, `$RUN` and `$RUN_URL` stand for the values of your CI.

```sh
keys=$(printf %s "$BRANCH" | grep -oE '[A-Z][A-Z0-9_]+-[0-9]+' | sort -u | jq -Rn '[inputs]')
[ "$keys" = '[]' ] && exit 0
jq -n --argjson keys "$keys" --argjson run "$RUN" --arg url "$RUN_URL" '{builds: [{
  pipelineId: "main", displayName: "Tests", buildNumber: $run, updateSequenceNumber: (now * 1000 | floor),
  state: "successful", lastUpdated: (now | todate), url: $url, issueKeys: $keys }]}' |
  curl -fsS https://tracker.example.org/rest/builds/0.1/bulk -H "Authorization: Bearer $token" \
    -H 'Content-Type: application/json' --data-binary @-
```

The answer lists the build under `acceptedBuilds` or, with a reason, under `rejectedBuilds`. It **doesn't say whether an issue
exists** or whether the program's account can see it.

- `updateSequenceNumber` decides which update is newer. An older one never replaces a newer one, and sending the same
  again changes nothing.
- States are `pending`, `in_progress`, `successful`, `failed`, `cancelled` and `unknown`. Deployments also have `rolled_back`.
- Issues are linked only by the keys or IDs in `issueKeys` and `associations`, not by what a title or message mentions.

| To send | Use |
|---|---|
| Builds | `POST /rest/builds/0.1/bulk` |
| Deployments | `POST /rest/deployments/0.1/bulk` |
| Commits, branches and pull requests | `POST /rest/devinfo/0.10/bulk` |

The published descriptions of these operations apply. The [list of limits](designs/a26-development-info.md) is in the design.
Gidora keeps the newest 10,000 entries of each program.
Nothing reacts to this data: no notifications, rules or webhooks, and the search doesn't find it.
