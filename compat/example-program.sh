#!/usr/bin/env bash
# Runs examples/what-changed against a real Gidora: signs in, gives permission,
# changes an issue and waits for the program to show it. Needs ./gidora, bash,
# curl, jq, openssl and Python 3.
#
# Settings, from the environment:
#   GIDORA_DATABASE_URL   an empty database
set -euo pipefail
cd "$(dirname "$0")/.."
: "${GIDORA_DATABASE_URL:?}"

work=$(mktemp -d)
gidora= program=
finish() {
	status=$?
	[ -z "$program" ] || kill "$program" || true
	[ -z "$gidora" ] || kill "$gidora" || true
	if [ "$status" != 0 ]; then
		echo '--- gidora'
		cat "$work/gidora.log" || true
		echo '--- program'
		cat "$work/program.log" || true
	fi
	rm -rf "$work"
	exit "$status"
}
trap finish EXIT

# Gidora sends these webhooks only over HTTPS and never to 127.0.0.1. So this
# uses the computer's own address, with a certificate for it.
ip=$(python3 -c 'import socket; s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.connect(("192.0.2.1", 9)); print(s.getsockname()[0])')
site=http://127.0.0.1:18492
public=https://$ip:18493
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=example -addext "subjectAltName=IP:$ip" \
	-keyout "$work/key.pem" -out "$work/cert.pem" 2>/dev/null

password=$(openssl rand -hex 16)
./gidora add-user -admin -email ada@example.com -name 'Ada Bello' <<<"$password"
SSL_CERT_FILE=$work/cert.pem GIDORA_URL=$site GIDORA_ADDR=127.0.0.1:18492 GIDORA_WEBHOOK_NETWORKS=$ip/32 \
	./gidora >"$work/gidora.log" 2>&1 &
gidora=$!
curl -fsS --retry 30 --retry-delay 1 --retry-connrefused "$site/healthz"
echo

# api METHOD PATH [BODY] is Ada in Gidora.
api() {
	printf '%s' "${3-}" | curl -sS --fail-with-body --max-time 30 -b "$work/ada" -c "$work/ada" \
		-X "$1" -H 'Content-Type: application/json' --data-binary @- "$site$2" >"$work/answer" ||
		{ echo "$1 $2 failed: $(cat "$work/answer")" >&2; return 1; }
	cat "$work/answer"
}
# browse ARGS is Ada's browser in the program.
browse() { curl -sS --max-time 30 --cacert "$work/cert.pem" -b "$work/browser" -c "$work/browser" "$@"; }
# shows TEXT waits until the program's page has it. Gidora may take some seconds.
shows() {
	for _ in {1..30}; do
		browse "$public/" >"$work/page"
		! grep -qF -- "$1" "$work/page" || return 0
		sleep 1
	done
	echo "The page never showed: $1"
	cat "$work/page"
	return 1
}
fail() { echo "$1"; exit 1; }

api POST /rest/gidora/1/session "$(jq -n --arg password "$password" '{email: "ada@example.com", $password}')" >/dev/null
me=$(api GET /rest/api/3/myself | jq -r .accountId)
api POST /rest/api/3/project "$(jq -n --arg me "$me" '{key: "DEMO", name: "Demo", projectTypeKey: "software", leadAccountId: $me}')" >/dev/null
api POST /rest/gidora/1/oauth/apps "$(jq -n --arg back "$public/back" '{name: "What changed", description: "", redirects: [$back],
	scopes: ["read:jira-work", "manage:jira-webhook", "offline_access"], confidential: true, active: true}')" >"$work/app"

start() {
	GIDORA_URL=$site PUBLIC_URL=$public LISTEN=$ip:18493 TLS_CERT=$work/cert.pem TLS_KEY=$work/key.pem \
		CLIENT_ID=$(jq -r .id "$work/app") CLIENT_SECRET=$(jq -r .secret "$work/app") \
		python3 -I examples/what-changed/what_changed.py >>"$work/program.log" 2>&1 &
	program=$!
	browse --retry 30 --retry-delay 1 --retry-connrefused -o /dev/null "$public/"
	shows 'Sign in with Gidora'
}
start

# allow leads from the program to Gidora, says yes there, and prints the way back.
# Gidora asks only the first time.
allow() {
	local query asked revision
	query=$(browse -o /dev/null -w '%{redirect_url}' -X POST "$public/connect")
	query=${query#*\?}
	asked=$(api POST /rest/gidora/1/oauth/consent "$(jq -n --arg query "$query" '{$query}')")
	! jq -er "select(.location).location" <<<"$asked" || return 0
	revision=$(jq -r .revision <<<"$asked")
	api POST /rest/gidora/1/oauth/consent "$(jq -n --arg query "$query" --arg revision "$revision" \
		'{$query, $revision, decision: "allow"}')" | jq -r .location
}

back=$(allow)
status=$(curl -sS --cacert "$work/cert.pem" -o /dev/null -w '%{http_code}' "$back")
[ "$status" = 400 ] || fail "Another browser could finish the sign-in: $status"
sign_in() {
	back=$(allow)
	status=$(browse -o /dev/null -w '%{http_code}' "$back")
	[ "$status" = 303 ] || fail "Signing in answered $status"
	shows 'Nothing yet'
}
sign_in

type=$(api GET /rest/api/3/project/DEMO | jq -r '[.issueTypes[] | select(.subtask | not)][0].id')
api POST /rest/api/3/issue "$(jq -n --arg type "$type" '{fields: {project: {key: "DEMO"}, issuetype: {id: $type}, summary: "Paint <b>the</b> door"}}')" >/dev/null
shows 'created <a href="'"$site"'/browse/DEMO-1">DEMO-1</a> Paint &lt;b&gt;the&lt;/b&gt; door'
api PUT /rest/api/3/issue/DEMO-1 '{"fields": {"summary": "Paint the gate"}}'
shows 'Paint the gate (summary)'

# After a restart the webhook from before is still there, and must not be in the way.
kill "$program"
wait "$program" || true
start
sign_in
api PUT /rest/api/3/issue/DEMO-1 '{"fields": {"summary": "Paint the fence"}}'
shows 'Paint the fence (summary)'

# What isn't signed with the right key is refused, and what comes twice counts once.
python3 -IB - <<'PYTHON'
import hashlib, hmac, importlib.util, json, types

spec = importlib.util.spec_from_file_location("example", "examples/what-changed/what_changed.py")
example = importlib.util.module_from_spec(spec)
spec.loader.exec_module(example)
person = example.Connection(types.SimpleNamespace(public="https://changes.example.org"))
person.key = "right"
body = json.dumps({"timestamp": 0, "webhookEvent": "jira:issue_updated"}).encode()
sign = lambda key: "sha256=" + hmac.new(key.encode(), body, hashlib.sha256).hexdigest()
assert not person.receive(body, sign("wrong"), "1")
assert not person.receive(body, "", "1")
assert not person.receive(body + b" ", sign("right"), "1")
assert not person.changes
assert person.receive(body, sign("right"), "1") and person.receive(body, sign("right"), "1")
assert len(person.changes) == 1
PYTHON

status=$(browse -o /dev/null -w '%{http_code}' -X POST "$public/events/unknown")
[ "$status" = 410 ] || fail "An unknown webhook address answered $status"

browse -o /dev/null -X POST "$public/disconnect"
shows 'Sign in with Gidora'
[ "$(api GET /rest/gidora/1/oauth/grants)" = '[]' ] || fail 'The permission is still there'
echo 'The example program works.'
