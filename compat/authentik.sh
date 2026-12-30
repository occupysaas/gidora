#!/usr/bin/env bash
# Lets a real authentik manage people and groups in Gidora with SCIM. CI runs it
# with an empty database. Needs docker, curl, jq, openssl and ./gidora.
#
# Settings, from the environment:
#   GIDORA_DATABASE_URL   an empty database
#   AUTHENTIK_POSTGRESQL__HOST, __PORT, __USER, __PASSWORD and __NAME
#                         another empty one, for authentik
set -euo pipefail
cd "$(dirname "$0")/.."
: "${GIDORA_DATABASE_URL:?}" "${AUTHENTIK_POSTGRESQL__HOST:?}"

image=ghcr.io/goauthentik/server:2026.11.1@sha256:14657b22a2a406c7f33bf4884c6bef5ae69ac328fd9e8df183adccd9b28f1c9d
site=http://127.0.0.1:18495
authentik=http://127.0.0.1:19000
work=$(mktemp -d)
gidora=
finish() {
	status=$?
	[ -z "$gidora" ] || kill "$gidora" || true
	if [ "$status" != 0 ]; then
		echo '--- gidora'
		cat "$work/gidora.log" || true
		for part in server worker; do
			echo "--- authentik $part"
			docker logs --tail 60 "gidora-compat-authentik-$part" 2>&1 | cut -c1-600 || true
		done
	fi
	docker rm --force --volumes gidora-compat-authentik-server gidora-compat-authentik-worker >/dev/null || true
	rm -rf "$work"
	exit "$status"
}
trap finish EXIT

key=$(openssl rand -hex 32)
# run PART PORT starts a part of authentik. Each needs three ports.
run() {
	docker run --detach --name "gidora-compat-authentik-$1" --network host --shm-size 512m \
		--env AUTHENTIK_POSTGRESQL__HOST --env AUTHENTIK_POSTGRESQL__PORT --env AUTHENTIK_POSTGRESQL__USER \
		--env AUTHENTIK_POSTGRESQL__PASSWORD --env AUTHENTIK_POSTGRESQL__NAME \
		--env AUTHENTIK_SECRET_KEY="$key" --env AUTHENTIK_BOOTSTRAP_TOKEN="$key" --env AUTHENTIK_BOOTSTRAP_PASSWORD="$key" \
		--env AUTHENTIK_WEB__BASE_URL="$authentik" --env AUTHENTIK_DISABLE_UPDATE_CHECK=true --env AUTHENTIK_ERROR_REPORTING__ENABLED=false \
		--env AUTHENTIK_LISTEN__HTTP="127.0.0.1:$2" --env AUTHENTIK_LISTEN__HTTPS="127.0.0.1:$(($2 + 1))" \
		--env AUTHENTIK_LISTEN__METRICS="127.0.0.1:$(($2 + 2))" \
		"$image" "$1" >/dev/null
}
run server 19000
run worker 19010

password=$(openssl rand -hex 16)
./gidora add-user -admin -email root@example.test -name 'Root' <<<"$password"
# Signing in isn't part of this, so nobody needs to answer at the issuer.
GIDORA_URL=$site GIDORA_ADDR=${site#http://} GIDORA_OIDC_ISSUER=https://localhost:9/ GIDORA_OIDC_CLIENT_ID=gidora \
	GIDORA_OIDC_CLIENT_SECRET=unused GIDORA_OIDC_NAME=authentik ./gidora >"$work/gidora.log" 2>&1 &
gidora=$!
curl -fsS --retry 30 --retry-delay 1 --retry-connrefused "$site/healthz"
echo

# call METHOD ADDRESS BODY [curl arguments]
call() {
	local method=$1 address=$2 body=$3
	shift 3
	printf '%s' "$body" | curl -sS --fail-with-body --max-time 60 -X "$method" -H 'Content-Type: application/json' \
		--data-binary @- "$@" "$address" >"$work/answer" || { echo "$method $address failed: $(head -c 2000 "$work/answer")" >&2; return 1; }
	cat "$work/answer"
}
# ours METHOD PATH [BODY] is the administrator in Gidora, and theirs the one in authentik.
ours() { call "$1" "$site$2" "${3-}" -b "$work/cookies" -c "$work/cookies"; }
theirs() { call "$1" "$authentik/api/v3$2" "${3-}" -H "Authorization: Bearer $key"; }
# until_true WHAT COMMAND... waits until the command succeeds.
until_true() {
	local what=$1
	shift
	for _ in {1..120}; do
		! "$@" >/dev/null 2>&1 || { echo "ok: $what"; return 0; }
		sleep 0.5
	done
	echo "It never happened: $what"
	return 1
}

ours POST /rest/gidora/1/session "$(jq -n --arg password "$password" '{email: "root@example.test", $password}')" >/dev/null
token=$(ours POST /rest/gidora/1/provisioning/main/token '{"keepOld": false}' | jq -r .token)

mapping() { theirs GET "/propertymappings/provider/scim/?managed=goauthentik.io/providers/scim/$1" | jq -er '.results[0].pk'; }
for _ in {1..300}; do
	! mapping group >/dev/null 2>&1 || break
	sleep 1
done
echo "authentik is ready after $SECONDS seconds"

# As the guide says: an application for the people in one group.
staff=$(theirs POST /core/groups/ '{"name": "Gidora"}' | jq -r .pk)
team=$(theirs POST /core/groups/ '{"name": "Team A"}' | jq -r .pk)
provider=$(theirs POST /providers/scim/ "$(jq -n --arg url "$site/rest/gidora/1/scim/v2" --arg token "$token" \
	--arg user "$(mapping user)" --arg group "$(mapping group)" --arg team "$team" \
	'{name: "Gidora", $url, $token, property_mappings: [$user], property_mappings_group: [$group], group_filters: [$team]}')" | jq -r .pk)
app=$(theirs POST /core/applications/ "$(jq -n --argjson provider "$provider" \
	'{name: "Gidora", slug: "gidora", backchannel_providers: [$provider]}')" | jq -r .pk)
theirs POST /policies/bindings/ "$(jq -n --arg app "$app" --arg staff "$staff" '{target: $app, group: $staff, order: 0}')" >/dev/null

# add NAME makes a person in authentik who may use Gidora.
add() {
	theirs POST /core/users/ "$(jq -n --arg name "$1" --arg staff "$staff" \
		'{username: ($name | ascii_downcase), $name, email: (($name | ascii_downcase) + "@example.test"), groups: [$staff]}')" | jq -r .pk
}
join() { theirs POST "/core/groups/$1/add_user/" "{\"pk\": $2}" >/dev/null; }
leave() { theirs POST "/core/groups/$1/remove_user/" "{\"pk\": $2}" >/dev/null; }
# person NAME JQ, members JQ and sent NAME ask Gidora: about someone, about those in
# its group, and whether authentik has sent a group with that name.
person() { ours GET '/rest/gidora/1/people?maxResults=100' | jq -e --arg name "$1" "[.[] | select(.user.displayName == \$name)] | length == 1 and (.[0] | $2)"; }
members() { ours GET "/rest/api/3/group/member?groupId=$group&includeInactiveUsers=true" | jq -e "[.values[].displayName] | sort | $1"; }
sent() { curl -fsS -G -H "Authorization: Bearer $token" --data-urlencode "filter=displayName eq \"$1\"" "$site/rest/gidora/1/scim/v2/Groups" | jq -e '.totalResults == 1'; }
not() { ! "$@"; }

ada=$(add Ada)
bob=$(add Bob)
until_true 'people are created, and authentik manages them' person Ada '.managedBy.id == "main" and .user.active'
until_true 'the second one too' person Bob .user.active
before=$(ours GET '/rest/gidora/1/people?maxResults=100' | jq -r '.[] | select(.user.displayName == "Bob").user.accountId')
until_true 'the group is sent' sent 'Team A'

group=$(ours POST /rest/api/3/group '{"name": "Support"}' | jq -r .groupId)
ours PUT /rest/gidora/1/sign-in-settings "$(jq -n --arg group "$group" \
	'{passwords: true, accountDomains: [], groupsSource: "scim", groups: [{providerGroup: "Team A", groupId: $group}]}')" >/dev/null
join "$team" "$ada"
join "$team" "$bob"
until_true 'people join a group' members '. == ["Ada", "Bob"]'
leave "$team" "$ada"
until_true 'someone leaves a group' members '. == ["Bob"]'

theirs PATCH "/core/users/$ada/" '{"name": "Ada Bello", "email": "ada.bello@example.test"}' >/dev/null
until_true 'a name and an address change' person 'Ada Bello' '.user.emailAddress == "ada.bello@example.test"'

theirs PATCH "/core/users/$bob/" '{"is_active": false}' >/dev/null
until_true 'someone is deactivated' person Bob '(.user.active | not) and .deactivatedByProvider'
theirs PATCH "/core/users/$bob/" '{"is_active": true}' >/dev/null
until_true 'someone is activated again' person Bob .user.active

# authentik only notices these two when it compares everyone, which it does each hour
# and when the provider is saved.
compare() { theirs PATCH "/providers/scim/$provider/" "{\"name\": \"$1\"}" >/dev/null; }
leave "$staff" "$bob"
compare 'Gidora without Bob'
until_true 'who may no longer use Gidora is deactivated' person Bob '.user.active | not'
join "$staff" "$bob"
compare 'Gidora with Bob'
until_true 'and comes back to the same account' person Bob ".user.active and .user.accountId == \"$before\""

theirs PATCH "/core/groups/$team/" '{"name": "Team B"}' >/dev/null
until_true 'a group gets another name' sent 'Team B'
theirs DELETE "/core/groups/$team/" >/dev/null
until_true 'a group is deleted' not sent 'Team B'
theirs DELETE "/core/users/$bob/" >/dev/null
until_true 'someone who is deleted there is deactivated here' person Bob '.user.active | not'

problem=$(ours GET /rest/gidora/1/provisioning | jq -r '.[0].problem // empty')
[ -z "$problem" ] || { echo "Gidora noted a problem: $problem"; exit 1; }
echo "authentik manages people and groups. This took $SECONDS seconds."
