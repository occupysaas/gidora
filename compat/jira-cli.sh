#!/usr/bin/env bash
# Runs the unmodified jira-cli against a running Gidora, and checks what it did
# through Gidora's own API. Needs bash, curl, jq and Linux on x86-64.
#
# Settings, from the environment:
#   GIDORA_URL        such as http://127.0.0.1:8080
#   COMPAT_EMAIL      an administrator made for this
#   COMPAT_PASSWORD
#
# It adds a project and an API token, and removes them at the end.
set -euo pipefail

version=1.7.0
checksum=b5e0ba4804f3f11f92c483d9a6ea9ebccec1c735cd2e12b0440cab9d7afd626a
: "${GIDORA_URL:?}" "${COMPAT_EMAIL:?}" "${COMPAT_PASSWORD:?}"

# Everything lives here, also what jira-cli takes for the home directory.
dir=$(mktemp -d)
mkdir "$dir/home"
key=C${EPOCHSECONDS: -8}
name="Compat $key"
token_id=
clean_up() {
	api DELETE "/rest/api/3/project/$key?enableUndo=false" >/dev/null 2>&1 || true
	[ -z "$token_id" ] || api DELETE "/rest/gidora/1/tokens/$token_id" >/dev/null || true
	rm -rf "$dir"
}
trap clean_up EXIT

# api METHOD PATH [BODY] sends a request without jira-cli.
api() {
	printf '%s' "${3-}" | curl -sS --fail-with-body --max-time 30 -b "$dir/cookies" -c "$dir/cookies" \
		-X "$1" -H 'Content-Type: application/json' --data-binary @- "$GIDORA_URL$2"
}

# Nothing from this shell reaches jira-cli, such as someone's own settings.
jira() {
	env -i PATH="$PATH" HOME="$dir/home" XDG_CONFIG_HOME="$dir/home/.config" TERM=dumb \
		JIRA_API_TOKEN="$token" timeout 60 "$dir/jira_${version}_linux_x86_64/bin/jira" "$@" </dev/null
}

# issue KEY FILTER [ARGS] checks an issue with a jq filter.
issue() {
	local found
	found=$(api GET "/rest/api/3/issue/$1")
	jq -e "${@:3}" "$2" >/dev/null <<<"$found" || { echo "wrong: $2 in $found"; return 1; }
}

same() { [ "$1" = "$2" ] || { printf 'got:\n%s\nwant:\n%s\n' "$1" "$2"; return 1; }; }

failed=0
# try runs a check in a subshell where any failing command ends it.
try() {
	set +e
	(set -e; "$@") >"$dir/output" 2>&1
	status=$?
	set -e
}
# check NAME FUNCTION
check() {
	try "$2"
	if [ $status = 0 ]; then echo "ok       $1"; return; fi
	echo "FAILED   $1"
	sed 's/^/         /' "$dir/output"
	failed=1
}
# missing NAME MESSAGE FUNCTION is a check that can't pass yet, and gives MESSAGE.
# When that changes, this fails: make it a check, and update docs/compat/clients.md.
missing() {
	try "$3"
	if [ $status != 0 ] && grep -qF -- "$2" "$dir/output"; then echo "missing  $1"; return; fi
	echo "CHANGED  $1: this no longer fails with \"$2\""
	sed 's/^/         /' "$dir/output"
	failed=1
}

curl -fsSL --retry 3 -o "$dir/jira.tar.gz" \
	"https://github.com/ankitpokhrel/jira-cli/releases/download/v$version/jira_${version}_linux_x86_64.tar.gz"
echo "$checksum  $dir/jira.tar.gz" | sha256sum --check --quiet
tar -xzf "$dir/jira.tar.gz" -C "$dir"

api POST /rest/gidora/1/session "$(jq -n '{email: env.COMPAT_EMAIL, password: env.COMPAT_PASSWORD}')" >/dev/null
made=$(api POST /rest/gidora/1/tokens '{"name":"jira-cli"}')
token=$(jq -r .token <<<"$made")
token_id=$(jq -r .id <<<"$made")
me=$(api GET /rest/api/3/myself)
account=$(jq -r .accountId <<<"$me")
person=$(jq -r .displayName <<<"$me")
api POST /rest/api/3/project "$(jq -n --arg key "$key" --arg name "$name" '{$key, $name}')" >/dev/null

configure() {
	jira init --installation cloud --server "$GIDORA_URL" --login "$COMPAT_EMAIL" --auth-type basic --project "$key" --board "$name"
	grep -q "key: $key" "$dir/home/.config/.jira/.config.yml"
}
current_user() { same "$(jira me)" "$COMPAT_EMAIL"; }
list_projects() { jira project list | grep -P "^$key\t+$name\t.*$person"; }
list_boards() {
	local id
	id=$(api GET "/rest/agile/1.0/board?projectKeyOrId=$key" | jq .values[0].id)
	jira board list | grep -P "^$id\t+$name\t+kanban"
}

create() {
	same "$(jira issue create -tBug -s'Checkout fails' -yHigh -lshop -lurgent -b$'Some **bold** text\n\nSecond part' --no-input --raw | jq -r .key)" "$key-1"
	issue "$key-1" '.fields | .summary == "Checkout fails" and .issuetype.name == "Bug" and .priority.name == "High"
		and .labels == ["shop", "urgent"] and .reporter.accountId == $me
		and [.description.content[].content[0].text] == ["Some *bold* text", "Second part"]' --arg me "$account"
	jira issue create -tTask -s'Update the prices' --no-input
	issue "$key-2" '.fields | .summary == "Update the prices" and .description == null and .priority.name == "Medium"'
}
list() {
	same "$(jira issue list --plain --no-headers --columns key,type,status,summary)" \
		"$key-2"$'\tTask\tTo Do\tUpdate the prices\n'"$key-1"$'\tBug\tTo Do\tCheckout fails'
	same "$(jira issue list --raw | jq -r '.[].key' | paste -sd' ')" "$key-2 $key-1"
	same "$(jira issue list --csv --columns key,priority | tail -n +2)" "$key-2,Medium"$'\n'"$key-1,High"
}
# keys ARGS prints what a filtered list finds.
keys() { jira issue list --plain --no-headers --columns key "$@" | paste -sd' '; }
filter() {
	same "$(keys -tBug -yHigh -lshop -s'To Do')" "$key-1"
	# With no results it says so and exits with 1.
	same "$(keys -s~'To Do' 2>&1 | grep -c 'No result found')" 1
	same "$(keys -r"$COMPAT_EMAIL" -ax --created -7d --updated-after 2020-01-01)" "$key-2 $key-1"
	same "$(keys --order-by priority --reverse)" "$key-2 $key-1"
	same "$(keys -q'summary ~ prices')" "$key-2"
	same "$(keys checkout)" "$key-1"
	same "$(keys --paginate 1)" "$key-2"
}
view() {
	local text part
	text=$(jira issue view "$key-1" --plain)
	for part in 'Checkout fails' 'Some *bold* text' 'Second part' 'To Do' High "$person" 'shop, urgent'; do
		grep -qF -- "$part" <<<"$text" || { echo "no \"$part\" in $text"; return 1; }
	done
}
edit() {
	jira issue edit "$key-1" -s'Payment fails' -yLow --no-input
	issue "$key-1" '.fields | .summary == "Payment fails" and .priority.name == "Low"
		and .labels == ["shop", "urgent"] and (.description.content | length) == 2'
	jira issue edit "$key-1" -b'New text' --no-input
	issue "$key-1" '.fields.summary == "Payment fails" and .fields.description.content[0].content[0].text == "New text"'
}
labels() {
	jira issue edit "$key-1" -l-urgent -lpayment --no-input
	issue "$key-1" '.fields.labels | sort == ["payment", "shop"]'
}
assign() {
	jira issue assign "$key-1" "$person"
	issue "$key-1" '.fields.assignee.accountId == $me' --arg me "$account"
	jira issue assign "$key-1" x
	issue "$key-1" '.fields.assignee == null'
	jira issue assign "$key-1" "$(jira me)"
	issue "$key-1" '.fields.assignee.accountId == $me' --arg me "$account"
	same "$(keys -a"$(jira me)")" "$key-1"
}
comment() {
	jira issue comment add "$key-1" $'I can repeat it\nevery time'
	api GET "/rest/api/3/issue/$key-1/comment" | jq -e '.total == 1 and
		[.comments[0].body.content[0].content[].text] == ["I can repeat it", null, "every time"]'
}
move() {
	jira issue move "$key-1" 'In Progress'
	issue "$key-1" '.fields.status.name == "In Progress"'
	same "$(keys -s'In Progress')" "$key-1"
}
move_comment() {
	jira issue move "$key-1" 'To Do' --comment 'Not yet'
	issue "$key-1" '.fields.status.name == "To Do"'
	api GET "/rest/api/3/issue/$key-1/comment" | jq -e '.comments[-1].body.content[0].content[0].text == "Not yet"'
}
link() {
	jira issue link "$key-1" "$key-2" Blocks
	issue "$key-1" '.fields.issuelinks | length == 1 and .[0].type.name == "Blocks" and .[0].outwardIssue.key == $other' --arg other "$key-2"
	issue "$key-2" '.fields.issuelinks[0].inwardIssue.key == $other' --arg other "$key-1"
}
unlink_issues() {
	jira issue unlink "$key-1" "$key-2"
	issue "$key-1" '(.fields.issuelinks // []) | length == 0'
	issue "$key-2" '(.fields.issuelinks // []) | length == 0'
}
delete() {
	jira issue delete "$key-2"
	same "$(api GET "/rest/api/3/search/jql?jql=project=$key&fields=summary" | jq -r '.issues[].key')" "$key-1"
}

internal_comment() { jira issue comment add "$key-1" 'Only for us' --internal; }
view_comment() { jira issue view "$key-1" --plain --comments 5 | tee /dev/stderr | grep -F 'I can repeat it'; }
date_words() {
	local word
	for word in today week month year; do
		same "$(keys --created "$word")" "$key-1"
		same "$(keys --updated "$word")" "$key-1"
	done
}
worklog() {
	jira issue worklog add "$key-1" "1h 30m" --comment 'Paired with the team' --no-input
	api GET "/rest/api/3/issue/$key-1/worklog" | jq -e '.total == 1 and .worklogs[0].timeSpentSeconds == 5400
		and .worklogs[0].comment.content[0].content[0].text == "Paired with the team"'
}
watch() {
	api DELETE "/rest/api/3/issue/$key-1/watchers?accountId=$account" >/dev/null
	jira issue watch "$key-1" "$person"
	api GET "/rest/api/3/issue/$key-1/watchers" | jq -e --arg me "$account" '.watchers | map(.accountId) | index($me) != null' >/dev/null
}
epic_key() { api GET "/rest/api/3/search/jql?fields=summary&jql=project=$key%20AND%20type=Epic" | jq -r '.issues[0].key'; }
epics() {
	jira epic create -n'Shop' -s'Shop' --no-input
	same "$(keys --type Epic)" "$(epic_key)"
}
epic_list() { same "$(jira epic list --table --plain --no-headers --columns key)" "$(epic_key)"; }
epic_issues() {
	local epic
	epic=$(epic_key)
	jira epic add "$epic" "$key-1"
	issue "$key-1" '.fields.parent.key == $epic' --arg epic "$epic"
	jira epic remove "$key-1"
	issue "$key-1" '.fields.parent == null'
}
board_id() { api GET "/rest/agile/1.0/board?projectKeyOrId=$key" | jq .values[0].id; }
sprints() {
	local id
	id=$(api POST /rest/agile/1.0/sprint "{\"name\":\"Week 1\",\"originBoardId\":$(board_id)}" | jq .id)
	api POST "/rest/agile/1.0/sprint/$id" '{"state":"active","startDate":"2027-01-04T09:00:00.000Z","endDate":"2027-01-18T09:00:00.000Z"}'
	jira sprint list --table --plain | grep 'Week 1'
}
active_sprint() { api GET "/rest/agile/1.0/board/$(board_id)/sprint?state=active" | jq -r '.values[0].id'; }
sprint_add() {
	jira sprint add "$(active_sprint)" "$key-1"
	issue "$key-1" '.fields.sprint.name == "Week 1"'
}
sprint_close() {
	local id
	id=$(active_sprint)
	jira sprint close "$id"
	api GET "/rest/agile/1.0/sprint/$id" | jq -e '.state == "closed"'
}

check 'configure without questions' configure
check 'show the current user' current_user
check 'list projects' list_projects
check 'list boards' list_boards
check 'create issues' create
check 'list issues' list
check 'filter issues' filter
check 'view an issue' view
check 'edit an issue' edit
check 'change labels' labels
check 'assign an issue' assign
check 'comment on an issue' comment
check 'move an issue' move
check 'comment while moving an issue' move_comment
check 'link issues' link
check 'remove a link' unlink_issues
check 'delete an issue' delete
missing 'internal comments are refused' properties: internal_comment
check 'comments when viewing an issue' view_comment
check 'filter by today, week, month or year' date_words
check 'add a worklog' worklog
check 'watch an issue' watch
check 'create an epic' epics
check 'list epics' epic_list
check 'add an issue to an epic, and remove it' epic_issues
check 'list sprints' sprints
check 'add an issue to a sprint' sprint_add
check 'close a sprint' sprint_close
exit $failed
