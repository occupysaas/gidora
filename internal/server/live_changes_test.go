package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/notifications"
)

// hears waits for a change of this issue, or of anything in the project if issue
// is empty. No event until then may have the ID that is hidden from this person.
func (s stream) hears(what, project, issue, hidden string) {
	s.t.Helper()
	want := `{"project":"` + project + `"}`
	if issue != "" {
		want = `"` + issue + `"`
	}
	for end := time.After(40 * time.Second); ; {
		select {
		case got := <-s.changed:
			if hidden != "" && strings.Contains(got, `"`+hidden+`"`) {
				s.t.Errorf("%s: heard of a hidden issue: %s", what, got)
			}
			if strings.Contains(got, want) {
				return
			}
		case <-end:
			s.t.Fatalf("%s: nothing was heard", what)
		}
	}
}

// drain forgets what was heard, when nothing about it can come any more.
func (s stream) drain() {
	time.Sleep(2500 * time.Millisecond)
	for len(s.changed) > 0 {
		<-s.changed
	}
}

func TestLiveChanges(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	farIDs(s)
	withLive(s, &notifications.Live{})
	project := s.one("SELECT id::text FROM projects WHERE key = 'DEMO'")
	stream := mei.listen()
	add := func() (id, path string) {
		made := ada.want(201, "POST", issuePath, newIssueBody("One"))
		return made.at("id").(string), issuePath + "/" + made.at("key").(string)
	}
	blocks := func(from, to string) {
		ada.want(201, "POST", linkPath, `{"type":{"name":"Blocks"},"inwardIssue":{"key":"`+from[len(issuePath)+1:]+`"},"outwardIssue":{"key":"`+to[len(issuePath)+1:]+`"}}`)
	}
	const worked = `{"timeSpentSeconds":60,"started":"2026-12-01T10:00:00.000+0000"}`
	_, other := add()
	// Each has an issue of its own, so that no event is taken for another one.
	// prepare returns the path of what is deleted.
	kinds := []struct {
		what    string
		prepare func(path string) string
		change  func(path, made string)
	}{
		{"a summary", nil, func(path, _ string) { ada.want(204, "PUT", path, `{"fields":{"summary":"Two"}}`) }},
		{"a comment", nil, func(path, _ string) { ada.want(201, "POST", path+"/comment", `{"body":`+whispered+`}`) }},
		{"a comment that goes", func(path string) string {
			return path + "/comment/" + ada.want(201, "POST", path+"/comment", `{"body":`+whispered+`}`).at("id").(string)
		}, nil},
		{"a worklog", nil, func(path, _ string) { ada.want(201, "POST", path+"/worklog?adjustEstimate=leave", worked) }},
		{"a worklog that goes", func(path string) string {
			return path + "/worklog/" + ada.want(201, "POST", path+"/worklog", worked).at("id").(string)
		}, nil},
		{"a file", nil, func(path, _ string) {
			ada.want(200, "POST", path+"/attachments", form("a.txt", "text/plain", "x"))
		}},
		{"a web link", nil, func(path, _ string) {
			ada.want(201, "POST", path+"/remotelink", `{"object":{"url":"https://example.com","title":"Site"}}`)
		}},
		{"a watcher", nil, func(path, _ string) { ada.want(204, "POST", path+"/watchers", `"`+s.mei+`"`) }},
		{"a vote", nil, func(path, _ string) { mei.want(204, "POST", path+"/votes", "") }},
		{"a link", nil, func(path, _ string) { blocks(path, other) }},
		{"a link to it that goes", func(path string) string {
			blocks(other, path)
			return linkPath + "/" + ada.want(200, "GET", path, "").at("fields", "issuelinks", 0, "id").(string)
		}, nil},
		{"its end", func(path string) string { return path }, nil},
	}
	ids, paths, made := make([]string, len(kinds)), make([]string, len(kinds)), make([]string, len(kinds))
	for i, kind := range kinds {
		ids[i], paths[i] = add()
		if kind.prepare != nil {
			made[i] = kind.prepare(paths[i])
		}
	}
	stream.hears("a new issue", project, ids[len(ids)-1], "")
	stream.drain()
	for i, kind := range kinds {
		if kind.change != nil {
			kind.change(paths[i], made[i])
		} else {
			ada.want(204, "DELETE", made[i], "")
		}
		stream.hears(kind.what, project, ids[i], "")
	}
}

func TestLiveChangesOfBoards(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	farIDs(s)
	withLive(s, &notifications.Live{})
	project := s.one("SELECT id::text FROM projects WHERE key = 'DEMO'")
	board := number(ada.want(200, "GET", "/rest/agile/1.0/board?projectKeyOrId=DEMO", "").at("values", 0, "id"))
	stream := mei.listen()
	for what, change := range map[string]func(){
		"a sprint": func() {
			ada.want(201, "POST", "/rest/agile/1.0/sprint", `{"name":"Dash","originBoardId":`+board+`}`)
		},
		"a quick filter": func() {
			ada.want(201, "POST", "/rest/gidora/1/board/"+board+"/quickfilter", `{"name":"Quick","jql":"labels = x"}`)
		},
		"an estimate": func() {
			s.exec("UPDATE projects SET backlog_without_finished = NOT backlog_without_finished WHERE key = 'DEMO'")
		},
	} {
		stream.drain()
		change()
		stream.hears(what, project, "", "")
	}
	stream.drain()
	// Numbers for new issues change the project too.
	s.exec("UPDATE projects SET last_issue_number = last_issue_number + 1")
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	equal(t, "a new issue names only itself", strings.Contains(<-stream.changed, `"issues"`), true)
}

func TestLiveChangesStayPrivate(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	farIDs(s) // an issue and its project would have the same one
	s.addUser("lea@example.com", "Lea Moreau", false)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	withLive(s, &notifications.Live{})
	project := s.one("SELECT id::text FROM projects WHERE key = 'DEMO'")
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"},{"type":"reporter"}]}`)
	add := func(c *client) string {
		return c.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	}
	secret, open := add(ada), add(ada)
	outside, member, insider := s.signIn("lea@example.com").listen(), mei.listen(), noam.listen()
	edit := func(issue, fields string) {
		t.Helper()
		ada.want(204, "PUT", issuePath+"/"+issue, `{"fields":{`+fields+`}}`)
	}
	restrict := `"security":{"id":"` + level + `"}`
	edit(secret, restrict)
	member.hears("an issue that goes away", project, secret, "")
	insider.hears("an issue with a level", project, secret, "")
	member.drain()

	edit(secret, `"summary":"Hidden"`)
	insider.hears("a hidden change", project, secret, "")
	ada.want(201, "POST", issuePath+"/"+secret+"/comment", `{"body":`+whispered+`}`)
	insider.hears("a hidden comment", project, secret, "")
	edit(open, `"summary":"For all"`)
	member.hears("a change for all", project, open, secret)

	// The reporter sees it too, before and after.
	edit(secret, `"reporter":{"accountId":"`+s.mei+`"}`)
	member.hears("becoming the reporter", project, secret, "")
	edit(secret, `"reporter":{"accountId":"`+s.ada+`"}`)
	member.hears("no longer being the reporter", project, secret, "")
	member.drain()

	// Not even that there are many.
	s.exec(`INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, reporter_account_id, level_id, rank)
		SELECT project_id, 1000 + n, type_id, status_id, priority_id, 'Many', reporter_account_id, level_id, rank + n
		FROM issues, generate_series(1, 30) n WHERE id = $1::bigint`, secret)
	insider.hears("many hidden issues", project, "", "")
	ada.want(204, "DELETE", issuePath+"/"+secret, "")
	insider.hears("a hidden issue that is deleted", project, secret, "")
	edit(open, `"summary":"For all again"`)
	select {
	case got := <-member.changed:
		equal(t, "all that Mei heard", got, fmt.Sprintf(`[{"project":"%s","issues":["%s"]}]`, project, open))
	case <-time.After(40 * time.Second):
		t.Fatal("Mei heard nothing")
	}
	select {
	case got := <-outside.changed:
		t.Errorf("Lea, who isn't in the project, heard %s", got)
	default:
	}
	equal(t, "someone without access", len(outside.changed), 0)
}
