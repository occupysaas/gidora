package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func commentBody(text string) string {
	return fmt.Sprintf(`{"body":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":%q}]}]}}`, text)
}

func addComment(c *client, issue, text string) (id string) {
	c.site.t.Helper()
	return c.want(201, "POST", issuePath+"/"+issue+"/comment", commentBody(text)).at("id").(string)
}

// changedAt reads a time as the API writes it.
func changedAt(t *testing.T, value any) time.Time {
	t.Helper()
	at, err := time.Parse("2006-01-02T15:04:05.000-0700", value.(string))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestComments(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	issueID := mei.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	if _, err := s.db.Exec(t.Context(), "UPDATE issues SET created_at = '2026-01-01', updated_at = '2026-01-01'"); err != nil {
		t.Fatal(err)
	}
	const comments = issuePath + "/DEMO-1/comment"
	equal(t, "no comments in the issue", mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "comment", "total"), 0.0)
	none := mei.want(200, "GET", comments, "")
	equal(t, "comments at first", len(none.at("comments").([]any)), 0)
	equal(t, "total at first", none.at("total"), 0.0)

	added := mei.want(201, "POST", comments, commentBody("First"))
	id := added.at("id").(string)
	equal(t, "self", added.at("self"), s.url+issuePath+"/"+issueID+"/comment/"+id)
	equal(t, "author", added.at("author", "accountId"), s.mei)
	equal(t, "own email", added.at("author", "emailAddress"), "mei@example.com")
	equal(t, "body", added.at("body", "content", 0, "content", 0, "text"), "First")
	equal(t, "updated", added.at("updated"), added.at("created"))
	issueUpdated := func() time.Time {
		return changedAt(t, mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "updated"))
	}
	if first := changedAt(t, added.at("created")); issueUpdated().Before(first) {
		t.Error("a new comment doesn't update the issue")
	}

	equal(t, "email for an administrator", ada.want(200, "GET", comments+"/"+id, "").at("author", "emailAddress"), "mei@example.com")
	if _, err := s.db.Exec(t.Context(), "UPDATE comments SET created_at = '2026-01-01'; UPDATE issues SET updated_at = '2026-01-01'"); err != nil {
		t.Fatal(err)
	}
	edited := mei.want(200, "PUT", comments+"/"+id, commentBody("Better"))
	equal(t, "edited body", edited.at("body", "content", 0, "content", 0, "text"), "Better")
	if !changedAt(t, edited.at("updated")).After(changedAt(t, edited.at("created"))) {
		t.Error("an edited comment has no later time")
	}
	if issueUpdated().Before(changedAt(t, edited.at("updated"))) {
		t.Error("an edited comment doesn't update the issue")
	}
	equal(t, "read again", mei.want(200, "GET", comments+"/"+id, "").at("updated"), edited.at("updated"))

	mei.want(204, "DELETE", comments+"/"+id, "")
	mei.want(404, "GET", comments+"/"+id, "")
	mei.want(404, "DELETE", comments+"/"+id, "")
	equal(t, "history of comments", mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("total"), 0.0)

	// An issue can be deleted with its comments and history.
	addComment(ada, "DEMO-1", "Last")
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Two"}}`)
	ada.want(204, "DELETE", issuePath+"/DEMO-1", "")
}

func TestCommentPages(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	for _, text := range []string{"a", "b", "c"} {
		addComment(mei, "DEMO-1", text)
	}
	for query, want := range map[string]string{
		"":                            "abc",
		"?orderBy=created":            "abc",
		"?orderBy=%2Bcreated":         "abc",
		"?orderBy=+created":           "abc",
		"?orderBy=-created":           "cba",
		"?maxResults=2":               "ab",
		"?maxResults=2&startAt=2":     "c",
		"?startAt=9":                  "",
		"?maxResults=0":               "",
		"?maxResults=1000&startAt=1":  "bc",
		"?orderBy=-created&startAt=2": "a",
	} {
		page := mei.want(200, "GET", issuePath+"/DEMO-1/comment"+query, "")
		got := ""
		for n := range page.at("comments").([]any) {
			got += page.at("comments", n, "body", "content", 0, "content", 0, "text").(string)
		}
		equal(t, "comments for "+query, got, want)
		equal(t, "total for "+query, page.at("total"), 3.0)
	}
	equal(t, "limit", mei.want(200, "GET", issuePath+"/DEMO-1/comment?maxResults=1000", "").at("maxResults"), 100.0)
	for _, query := range []string{"?orderBy=author", "?startAt=-1", "?maxResults=x"} {
		mei.want(400, "GET", issuePath+"/DEMO-1/comment"+query, "")
	}
}

func TestCommentErrors(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const comments = issuePath + "/DEMO-1/comment"
	id := addComment(mei, "DEMO-1", "Stays")
	good := strings.TrimSuffix(commentBody("x"), "}")
	doc := func(content string) string { return `{"body":{"type":"doc","version":1,"content":[` + content + `]}}` }
	for _, tt := range []struct{ name, body, field string }{
		{"nothing", `{}`, "body"},
		{"null", `{"body":null}`, "body"},
		{"plain text", `{"body":"text"}`, "body"},
		{"no content", doc(""), "body"},
		{"blank paragraphs", doc(`{"type":"paragraph"},{"type":"paragraph","content":[{"type":"text","text":" "},{"type":"hardBreak"}]}`), "body"},
		{"script link", doc(`{"type":"paragraph","content":[{"type":"text","text":"x","marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]}]}`), "body"},
		{"long text", commentBody(strings.Repeat("x", 32768)), "body"},
		{"visibility", good + `,"visibility":{"type":"role","value":"Administrators"}}`, "visibility"},
		{"properties", good + `,"properties":[]}`, "properties"},
		{"author", good + `,"author":{"accountId":"x"}}`, "author"},
	} {
		for method, path := range map[string]string{"POST": comments, "PUT": comments + "/" + id} {
			if mei.want(400, method, path, tt.body).at("errors", tt.field) == nil {
				t.Errorf("%s, %s: no error for %s", method, tt.name, tt.field)
			}
		}
	}
	mei.want(400, "POST", comments, ``)
	mei.want(400, "POST", comments, `{"body":{"type":"doc","version":1,"content":[{"type":"text","text":"a\u0000b"}]}}`)
	page := mei.want(200, "GET", comments, "")
	equal(t, "comments after refusals", page.at("total"), 1.0)
	equal(t, "text after refusals", page.at("comments", 0, "body", "content", 0, "content", 0, "text"), "Stays")

	// A rule or an image is something to say, even without text.
	mei.want(201, "POST", comments, doc(`{"type":"rule"}`))
	mei.want(201, "POST", comments, good+`,"visibility":null}`)

	mei.want(404, "GET", issuePath+"/DEMO-1/nothing/"+id, "")

	// A comment belongs to one issue.
	mei.want(201, "POST", issuePath, newIssueBody("Two"))
	for _, path := range []string{issuePath + "/DEMO-2/comment/" + id, comments + "/x", comments + "/1"} {
		mei.want(404, "GET", path, "")
		mei.want(404, "PUT", path, commentBody("x"))
		mei.want(404, "DELETE", path, "")
	}
}

func TestCommentPermissions(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noamID, "")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const comments = issuePath + "/DEMO-1/comment/"

	byMei := addComment(mei, "DEMO-1", "Mine")
	for _, other := range []*client{ada, noam} {
		other.want(403, "PUT", comments+byMei, commentBody("Yours"))
	}
	noam.want(403, "DELETE", comments+byMei, "")
	equal(t, "text after refusals", noam.want(200, "GET", comments+byMei, "").at("body", "content", 0, "content", 0, "text"), "Mine")
	ada.want(204, "DELETE", comments+byMei, "") // an administrator

	byAda := addComment(ada, "DEMO-1", "Mine")
	noam.want(403, "DELETE", comments+byAda, "")
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"leadAccountId":"`+s.mei+`"}`)
	mei.want(403, "PUT", comments+byAda, commentBody("Yours"))
	mei.want(204, "DELETE", comments+byAda, "") // the project lead
}

func TestCommentsAndHistoryArePrivate(t *testing.T) {
	t.Parallel()
	s, ada, _, noam, noamID := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Hidden"))
	id := addComment(ada, "DEMO-1", "Hidden")
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Still hidden"}}`)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"OPEN","name":"Open"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/OPEN/member/"+noamID, "")
	noam.want(201, "POST", issuePath, strings.Replace(newIssueBody("Seen"), "DEMO", "OPEN", 1))

	missing := noam.want(404, "GET", issuePath+"/DEMO-99", "").at("errorMessages", 0)
	const comments = issuePath + "/DEMO-1/comment"
	for _, r := range [][3]string{
		{"GET", comments, ""},
		{"POST", comments, commentBody("x")},
		{"GET", comments + "/" + id, ""},
		{"PUT", comments + "/" + id, commentBody("x")},
		{"DELETE", comments + "/" + id, ""},
		{"GET", issuePath + "/DEMO-1/changelog", ""},
	} {
		equal(t, r[0]+" "+r[1], noam.want(404, r[0], r[1], r[2]).at("errorMessages", 0), missing)
		s.anonymous().want(401, r[0], r[1], r[2])
	}
	// Not through an issue that Noam can see either.
	noam.want(404, "GET", issuePath+"/OPEN-1/comment/"+id, "")
	equal(t, "comments after refusals", ada.want(200, "GET", comments, "").at("total"), 1.0)

	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	ada.want(404, "GET", comments, "")
	ada.want(404, "GET", issuePath+"/DEMO-1/changelog", "")
}

func TestHistory(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	text := func(word string) string {
		return `{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"` + word + `"}]}]}`
	}
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"One","labels":["a","b"],"description":`+text("x")+`}}`)
	const log = issuePath + "/DEMO-1/changelog"
	equal(t, "entries for a new issue", mei.want(200, "GET", log, "").at("total"), 0.0)

	// Values that stay the same aren't changes, also when written differently.
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":" One ","priority":{"name":"Medium"},"labels":["b","a"],"assignee":null,
		"description":{"content":[{"content":[{"text":"x","type":"text"}],"type":"paragraph"}],"version":1,"type":"doc"}}}`)
	mei.want(204, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":null}`)
	mei.want(400, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Refused","duedate":"never"}}`)
	equal(t, "entries without a change", mei.want(200, "GET", log, "").at("total"), 0.0)

	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Two","description":`+text("y")+`,"issuetype":{"name":"Bug"},"priority":{"name":"High"},
		"assignee":{"accountId":"`+s.mei+`"},"labels":["a","c"],"duedate":"2027-01-31","reporter":{"accountId":"`+s.ada+`"}}}`)
	mei.want(204, "PUT", issuePath+"/DEMO-1/assignee", `{"accountId":"`+s.ada+`"}`)
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"assignee":null,"duedate":null}}`)

	page := mei.want(200, "GET", log, "")
	equal(t, "total", page.at("total"), 3.0)
	equal(t, "isLast", page.at("isLast"), true)
	equal(t, "author", page.at("values", 0, "author", "accountId"), s.ada)
	equal(t, "email of someone else", page.at("values", 0, "author", "emailAddress"), nil)
	changedAt(t, page.at("values", 0, "created"))
	check := func(entry int, want [][5]string) {
		t.Helper()
		items := page.at("values", entry, "items").([]any)
		equal(t, fmt.Sprintf("changes in entry %d", entry), len(items), len(want))
		for n, w := range want {
			got := [5]string{}
			for k, name := range []string{"field", "from", "fromString", "to", "toString"} {
				got[k], _ = page.at("values", entry, "items", n, name).(string)
			}
			equal(t, "change", got, w)
			equal(t, "fieldId", page.at("values", entry, "items", n, "fieldId"), w[0])
		}
	}
	check(0, [][5]string{
		{"summary", "", "One", "", "Two"},
		{"description"},
		{"issuetype", "1", "Task", "2", "Bug"},
		{"priority", "3", "Medium", "2", "High"},
		{"assignee", "", "", s.mei, "Mei Tanaka"},
		{"labels", "", "b a", "", "a c"},
		{"duedate", "", "", "", "2027-01-31"},
		{"reporter", s.mei, "Mei Tanaka", s.ada, "Ada Bello"},
	})
	check(1, [][5]string{{"assignee", s.mei, "Mei Tanaka", s.ada, "Ada Bello"}})
	check(2, [][5]string{{"assignee", s.ada, "Ada Bello", "", ""}, {"duedate", "", "2027-01-31", "", ""}})

	first := mei.want(200, "GET", log+"?maxResults=2", "")
	equal(t, "entries on a page", len(first.at("values").([]any)), 2)
	equal(t, "isLast", first.at("isLast"), false)
	second := mei.want(200, "GET", strings.TrimPrefix(first.at("nextPage").(string), s.url), "")
	equal(t, "next page", second.at("values", 0, "id"), page.at("values", 2, "id"))
	equal(t, "isLast", second.at("isLast"), true)
	mei.want(400, "GET", log+"?startAt=x", "")
	mei.want(404, "GET", issuePath+"/DEMO-9/changelog", "")
}

func TestCommentField(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	hidden := l.add(l.mei, quiet)
	open := addComment(l.ada, "DEMO-1", "Open")
	member := l.noam.want(200, "GET", oneIssue, "")
	equal(t, "total for a member", member.at("fields", "comment", "total"), 1.0)
	equal(t, "listed for a member", len(member.at("fields", "comment", "comments").([]any)), 1)
	equal(t, "only open", member.at("fields", "comment", "comments", 0, "id"), open)
	equal(t, "start", member.at("fields", "comment", "startAt"), 0.0)
	equal(t, "max results", member.at("fields", "comment", "maxResults"), 1.0)
	reader := l.mei.want(200, "GET", oneIssue, "")
	equal(t, "total for a reader", reader.at("fields", "comment", "total"), 2.0)
	equal(t, "first", reader.at("fields", "comment", "comments", 0, "id"), hidden)
	equal(t, "second", reader.at("fields", "comment", "comments", 1, "id"), open)
	only := l.noam.want(200, "GET", oneIssue+"?fields=comment", "")
	if fields := only.at("fields").(map[string]any); len(fields) != 1 || fields["comment"] == nil {
		t.Errorf("fields = %v, want only comment", fields)
	}
	summary := l.noam.want(200, "GET", oneIssue+"?fields=summary", "")
	if _, has := summary.at("fields").(map[string]any)["comment"]; has {
		t.Errorf("comment shown without asking: %v", summary.at("fields"))
	}
}
