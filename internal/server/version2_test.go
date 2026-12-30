package server

import (
	"fmt"
	"strings"
	"testing"
)

// What jira-cli sends. compat/jira-cli.sh runs the real one.
func TestVersion2(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const v2 = "/rest/api/2"
	equal(t, "myself", mei.want(200, "GET", v2+"/myself", "").at("accountId"), s.mei)
	equal(t, "server", mei.want(200, "GET", v2+"/serverInfo", "").at("deploymentType"), "Cloud")
	mei.want(200, "GET", v2+"/field", "")
	mei.want(404, "GET", v2+"/issue/DEMO-1", "")

	mei.want(201, "POST", v2+"/issue", `{"update":{},"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Bug"},"summary":"One",
		"description":"First *line*\r\nsecond\n\nNext\n\n"}}`)
	equal(t, "version 2 issue", mei.want(200, "GET", v2+"/issue/DEMO-1", "").at("fields", "summary"), "One")
	noam.want(404, "GET", v2+"/issue/DEMO-1", "")
	content := func(at ...any) any {
		return mei.want(200, "GET", issuePath+"/DEMO-1", "").at(append([]any{"fields", "description"}, at...)...)
	}
	equal(t, "text", content("content", 0, "content", 0, "text"), "First *line*")
	equal(t, "line break", content("content", 0, "content", 1, "type"), "hardBreak")
	equal(t, "second line", content("content", 0, "content", 2, "text"), "second")
	equal(t, "second paragraph", content("content", 1, "content", 0, "text"), "Next")

	const issue = v2 + "/issue/DEMO-1"
	const worklog = issue + "/worklog"
	mei.want(204, "PUT", issue, `{"update":{"summary":[{"set":"Two"}]},"fields":{"parent":{}}}`)
	equal(t, "text that wasn't sent", content("content", 1, "content", 0, "text"), "Next")
	mei.want(204, "PUT", issue, `{"update":{"description":[{"set":"New"}]},"fields":{"parent":{}}}`)
	equal(t, "new text", content("content", 0, "content", 0, "text"), "New")
	mei.want(204, "PUT", issue, `{"fields":{"description":" \n"}}`)
	equal(t, "no text", content(), nil)
	mei.want(400, "PUT", issue, `{"fields":{"parent":{"key":"DEMO-1"}}}`)
	mei.want(400, "PUT", issue, `not JSON`)
	mei.want(413, "PUT", issue, `{"fields":{"description":"`+strings.Repeat("x", 1<<20)+`"}}`)

	const public = `"properties":[{"key":"sd.public.comment","value":{"internal":false}}]`
	mei.want(201, "POST", issue+"/comment", `{"body":"Hello",`+public+`}`)
	comment := mei.want(200, "GET", issuePath+"/DEMO-1/comment", "")
	equal(t, "comment", comment.at("comments", 0, "body", "content", 0, "content", 0, "text"), "Hello")
	for _, properties := range []string{
		strings.Replace(public, "false", "true", 1), strings.Replace(public, `"internal":false`, "", 1),
		strings.Replace(public, "sd.public.comment", "other", 1), `"properties":[]`, `"visibility":{"type":"role","value":"x"}`,
	} {
		mei.want(400, "POST", issue+"/comment", `{"body":"Hello",`+properties+`}`)
	}
	mei.want(400, "POST", issue+"/comment", `{"body":" "}`)

	mei.want(204, "POST", issue+"/transitions", `{"update":{},"fields":{},"transition":{"id":"2","name":"In Progress"}}`)
	equal(t, "status", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "status", "name"), "In Progress")

	entry := mei.want(201, "POST", worklog, `{"timeSpent":"1h 30m","comment":"Checked *logs*\r\nnext"}`)
	equal(t, "worklog seconds", entry.at("timeSpentSeconds"), 5400.0)
	equal(t, "worklog text", entry.at("comment", "content", 0, "content", 0, "text"), "Checked *logs*")
	equal(t, "worklog line", entry.at("comment", "content", 0, "content", 2, "text"), "next")
	mei.want(201, "POST", worklog, `{"timeSpent":"30m","comment":""}`)

	// The same rules about who may do what.
	noam.want(404, "PUT", issue, `{"fields":{"summary":"x"}}`)
	noam.want(404, "POST", issue+"/comment", `{"body":"x"}`)
	noam.want(404, "POST", worklog, `{"timeSpent":"1h"}`)
	noam.want(404, "DELETE", issue, "")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	mei.want(403, "PUT", issue, `{"fields":{"summary":"x"}}`)
	mei.want(403, "POST", issue+"/comment", `{"body":"x"}`)
	mei.want(403, "DELETE", issue, "")
	mei.want(403, "POST", worklog, `{"timeSpent":"1h"}`)
	s.anonymous().want(401, "PUT", issue, `{"fields":{"summary":"x"}}`)
	ada.want(204, "DELETE", issue, "")
}

func TestVersion2Projects(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const project, meta = "/rest/api/2/project", "/rest/api/2/issue/createmeta"
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SECRET","name":"Secret"}`)
	keys := func(r reply) string {
		var out []string
		for i := range r.body.([]any) {
			out = append(out, r.at(i, "key").(string))
		}
		return strings.Join(out, " ")
	}
	for _, tt := range []struct {
		name string
		c    *client
		want string
	}{{"an administrator", ada, "DEMO SECRET"}, {"a member", mei, "DEMO"}, {"an outsider", noam, ""}} {
		equal(t, "projects for "+tt.name, keys(tt.c.want(200, "GET", project+"?expand=lead", "")), tt.want)
		equal(t, "createmeta for "+tt.name, keys(reply{t, tt.c.want(200, "GET", meta, "").at("projects")}), tt.want)
	}
	s.anonymous().want(401, "GET", project, "")
	s.anonymous().want(401, "GET", meta, "")

	equal(t, "a hidden project", fmt.Sprint(mei.want(200, "GET", meta+"?projectKeys=SECRET", "").at("projects")), "[]")
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOP"}`)
	found := mei.want(200, "GET", meta+"?projectKeys=NONE,DEMO&expand=projects.issuetypes.fields", "")
	equal(t, "found by a former key", found.at("projects", 0, "key"), "SHOP")
	equal(t, "type", found.at("projects", 0, "issuetypes", 1, "name"), "Bug")
	equal(t, "field", found.at("projects", 0, "issuetypes", 1, "fields", "summary", "required"), true)
	equal(t, "without expand", mei.want(200, "GET", meta, "").at("projects", 0, "issuetypes", 0, "fields"), nil)
}

func TestSearchByEmail(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const own, other = `reporter = "MEI@example.com" AND createdDate > -1d AND updatedDate > -1d`, `reporter = "ada@example.com"`
	equal(t, "own address", mei.want(200, "POST", countPath, searchBody(own)).at("count"), 1.0)
	equal(t, "for an administrator", ada.want(200, "POST", countPath, searchBody(own)).at("count"), 1.0)
	// Ada is visible to Mei, but her address is not.
	hidden := mei.want(400, "POST", countPath, searchBody(other)).at("errorMessages", 0)
	missing := mei.want(400, "POST", countPath, searchBody(`reporter = "nobody@example.com"`)).at("errorMessages", 0)
	equal(t, "answer for a hidden address", hidden, missing)
}
