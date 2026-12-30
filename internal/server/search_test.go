package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const (
	searchPath = "/rest/api/3/search/jql"
	countPath  = "/rest/api/3/search/approximate-count"
	parsePath  = "/rest/api/3/jql/parse"
)

func searchBody(query string) string {
	body, _ := json.Marshal(map[string]string{"jql": query})
	return string(body)
}

func TestSearchVisibility(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	id := mei.want(201, "POST", issuePath, newIssueBody("Private")).at("id").(string)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOW","name":"Shop floor"}`)
	for _, path := range []string{searchPath, countPath, parsePath} {
		s.anonymous().want(401, "POST", path, "{}")
	}
	s.anonymous().want(401, "GET", searchPath, "")
	for _, query := range []string{"", "status = Done OR priority = Medium", "NOT (priority = High AND status = Done)"} {
		equal(t, query, noam.want(200, "POST", countPath, searchBody(query)).at("count"), float64(0))
		equal(t, query, len(noam.want(200, "POST", searchPath, searchBody(query)).at("issues").([]any)), 0)
		equal(t, query, mei.want(200, "POST", countPath, searchBody(query)).at("count"), float64(1))
	}
	// Types are only known from projects.
	equal(t, "type", mei.want(200, "POST", countPath, searchBody("type = Task")).at("count"), float64(1))
	equal(t, "type", noam.want(400, "POST", countPath, searchBody("type = Task")).at("errorMessages", 0),
		noam.want(400, "POST", countPath, searchBody("type = None")).at("errorMessages", 0))
	for _, q := range []string{"project = demo", "project = SHOW", `project = "sHoP Floor"`, "key = demo-1", "key = SHOW-1", "id = " + id, `reporter = "` + s.mei + `"`} {
		got := mei.want(200, "GET", searchPath+"?fields=summary&fields=assignee&jql="+url.QueryEscape(q), "")
		equal(t, q, got.at("issues", 0, "key"), "SHOW-1")
		equal(t, q, len(got.at("issues", 0, "fields").(map[string]any)), 2)
		equal(t, q, got.at("issues", 0, "fields", "summary"), "Private")
		field, _, _ := strings.Cut(q, " = ")
		hidden := noam.want(400, "POST", searchPath, searchBody(q))
		absent := noam.want(400, "POST", searchPath, searchBody(field+" = missing"))
		equal(t, q, hidden.at("errorMessages", 0), absent.at("errorMessages", 0))
	}
	mei.want(400, "POST", countPath, searchBody(`assignee = "`+noamID+`"`))
	mei.want(400, "POST", countPath, searchBody(`assignee = "Noam Levy"`))
	equal(t, "by name", mei.want(200, "POST", countPath, searchBody(`reporter = "mei tanaka"`)).at("count"), float64(1))
	got := mei.want(200, "POST", searchPath, `{"jql":"project IN (demo, SHOW) AND reporter=currentUser()"}`)
	equal(t, "default fields", len(got.at("issues", 0).(map[string]any)), 1)
	equal(t, "id", got.at("issues", 0, "id"), id)
	ada.want(204, "DELETE", "/rest/gidora/1/project/SHOW/member/"+s.mei, "")
	equal(t, "former member still reported the issue", ada.want(200, "POST", countPath, searchBody(`reporter = "`+s.mei+`"`)).at("count"), float64(1))
	equal(t, "access removed", mei.want(200, "POST", countPath, "{}").at("count"), float64(0))
}

func TestSearchOperators(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Bug"},"summary":"Alpha % _ a\\b","labels":["shop","web"],"assignee":{"accountId":"`+s.mei+`"},"duedate":"2027-01-01","description":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"Bo"},{"type":"text","text":"njour שלום café Straße ação"}]}]}}}`)
	_, err := s.db.Exec(t.Context(), `UPDATE issues SET status_id=3, created_at='2027-01-01 00:00+00', updated_at='2027-01-01 00:00+00'
 WHERE project_id IN (SELECT visible_projects($1))`, s.mei)
	if err != nil {
		t.Fatal(err)
	}
	s.exec("INSERT INTO issue_resolutions (issue_id, resolution_id) SELECT max(id), 1 FROM issues i")
	check := func(q string, n int) {
		t.Helper()
		equal(t, q, mei.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
	}
	for field, v := range map[string]string{
		"project": "demo", "type": "bUg", "status": "done", "statusCategory": "3", "key": "DEMO-1", "priority": "medium", "resolution": "Done",
		"assignee": "currentUser()", "reporter": "currentUser()", "labels": "web", "created": "2027-01-01", "updated": `"2027/01/01 00:00"`, "due": "2027-01-01",
	} {
		check(field+" = "+v, 1)
		check(field+" != "+v, 0)
		check(field+" IN ("+v+","+v+")", 1)
		check(field+" NOT IN ("+v+")", 0)
		switch field {
		case "key", "priority", "created", "updated", "due":
			check(field+" < "+v, 0)
			check(field+" <= "+v, 1)
			check(field+" > "+v, 0)
			check(field+" >= "+v, 1)
		}
	}
	for _, field := range []string{"priority", "resolution", "assignee", "reporter", "labels", "duedate", "description"} {
		check(field+" IS EMPTY", 0)
		check(field+" IS NOT EMPTY", 1)
	}
	for field, v := range map[string]string{"summary": "alpha", "description": "BONJOUR", "text": `"שלום ALPHA CAFÉ Straße ação"`} {
		check(field+" ~ "+v, 1)
		check(field+" !~ "+v, 0)
	}
	for _, q := range []string{`summary ~ "%"`, `summary ~ "_"`, `summary ~ "a\\b"`, "priority > low AND priority < high", "statusCategory = done AND resolution = 1", "due = \"2027-01-01 12:34\""} {
		check(q, 1)
	}
	for _, q := range []string{`summary ~ "'; DROP TABLE issues; --"`, `labels = "'; DROP TABLE issues; --"`, `summary ~ "a%"`, `text ~ "paragraph"`, `text ~ "alpha absent"`} {
		check(q, 0)
	}
	mei.want(201, "POST", issuePath, newIssueBody("Other"))
	for _, q := range []string{"labels != web", "labels NOT IN (shop)", "assignee != currentUser()", "resolution NOT IN (Done)", "duedate != 2027-01-01", "description !~ bonjour", `summary ~ "%_"`} {
		check(q, 0)
	}
	check("labels = EMPTY AND assignee IS NULL AND resolution IS EMPTY AND description IS EMPTY", 1)
	check("created >= -1d AND created <= +1d AND key=DEMO-2", 1)
	check("created >= startOfDay() AND key=DEMO-2", 1)
	check("created < startOfDay() AND key=DEMO-2", 0)
	check("created >= startOfWeek() AND created >= startOfMonth() AND created >= startOfYear() AND key=DEMO-2", 1)
	check("updated >= startOfDay() AND key=DEMO-2", 1)
	mei.want(400, "POST", countPath, searchBody("created >= startOfDay(1)"))
	// Index prefixes must not turn long words into false matches.
	word := strings.Repeat("a", 3000)
	mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"description":{"type":"doc","version":1,"content":[{"type":"text","text":"`+word+`"}]}}}`)
	check("text ~ "+word, 1)
	check("text ~ "+word+"b", 0)

}

func TestSearchPages(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		mei.want(201, "POST", issuePath, newIssueBody(name))
	}
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"duedate":"2027-02-01"}}`)
	mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"duedate":"2027-01-01"}}`)
	page := func(query, token string) reply {
		return mei.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"nextPageToken":%q,"fields":["summary"],"maxResults":1}`, query, token))
	}
	for order, want := range map[string]string{"ASC": "2143", "DESC": "1243"} {
		query := "ORDER BY duedate " + order + ", status ASC"
		token := ""
		for n, key := range want {
			got := page(query, token)
			equal(t, order, got.at("issues", 0, "key"), "DEMO-"+string(key))
			equal(t, "last", got.at("isLast"), n == 3)
			if n < 3 {
				token = got.at("nextPageToken").(string)
			} else {
				equal(t, "no next", got.at("nextPageToken"), nil)
			}
		}
	}
	token := page("", "").at("nextPageToken").(string)
	mei.want(201, "POST", issuePath, newIssueBody("Added"))
	equal(t, "stable", page("", token).at("issues", 0, "key"), "DEMO-3")
	ada.want(400, "GET", searchPath+"?nextPageToken="+token, "")
	ada.want(204, "DELETE", issuePath+"/DEMO-4", "")
	mei.want(400, "GET", searchPath+"?nextPageToken="+token, "")
	token = page("", "").at("nextPageToken").(string)
	mei.want(400, "GET", searchPath+"?jql=order+by+key&nextPageToken="+token, "")
	mei.want(400, "GET", searchPath+"?jql=type=Task&nextPageToken="+token, "")
	mei.want(400, "GET", searchPath+"?nextPageToken="+token[1:]+token[:1], "")
	mei.want(400, "GET", searchPath+"?nextPageToken=bad", "")
}

func TestSearchInput(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	for _, body := range []string{"null", `{"maxResults":0}`, `{"maxResults":-1}`, `{"fields":42}`, `{"jql":"status = missing"}`, `{"jql":"updated > 999999999999999999999w"}`} {
		mei.want(400, "POST", searchPath, body)
	}
	mei.want(400, "GET", searchPath+"?maxResults=x", "")
	for path, body := range map[string]string{searchPath: searchBody("type ="), countPath: searchBody("type ="), parsePath: `{"queries":["type ="]}`} {
		got := mei.want(400, "POST", path, body)
		if !strings.Contains(got.at("errorMessages", 0).(string), "line 1, column") {
			t.Error(got.body)
		}
	}
	got := mei.want(200, "POST", parsePath+"?validation=strict", `{"queries":["NOT (type IN (Bug, Task) OR assignee=currentUser()) ORDER BY created DESC","due IS EMPTY"]}`)
	equal(t, "sort", got.at("queries", 0, "structure", "orderBy", "fields", 0, "direction"), "desc")
	equal(t, "not", got.at("queries", 0, "structure", "where", "operator"), "not")
	equal(t, "list", got.at("queries", 0, "structure", "where", "clauses", 0, "clauses", 0, "operand", "values", 1, "value"), "Task")
	equal(t, "empty", got.at("queries", 1, "structure", "where", "operand", "keyword"), "empty")
	got = mei.want(200, "POST", parsePath+"?validation=strict", `{"queries":["created >= startOfDay()"]}`)
	equal(t, "date function", got.at("queries", 0, "structure", "where", "operand", "function"), "startOfDay")
	equal(t, "no arguments", fmt.Sprint(got.at("queries", 0, "structure", "where", "operand", "arguments")), "[]")
	const unknown = `{"queries":["project=missing"]}`
	mei.want(400, "POST", parsePath, unknown)
	mei.want(200, "POST", parsePath+"?validation=none", unknown)
	mei.want(200, "POST", parsePath+"?validation=warn", unknown).at("queries", 0, "warnings", 0)
}
