package server

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// These tests read the contract, so they also cover operations that are added
// later. See docs/designs/k2-review-access.md.

type operation struct {
	ID         string `json:"operationId"`
	Parameters []struct{ Name, In string }
	Body       struct {
		Content map[string]struct {
			Schema struct {
				Ref        string `json:"$ref"`
				Properties map[string]any
			}
		}
	} `json:"requestBody"`
	Method string
	Path   string
	fields []string // of the request's body
}

func operations(t *testing.T) (all []operation) {
	t.Helper()
	data, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths      map[string]map[string]operation
		Components struct {
			Schemas map[string]struct{ Properties map[string]any }
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	for path, methods := range contract.Paths {
		for method, op := range methods {
			op.Method, op.Path = strings.ToUpper(method), path
			for _, content := range op.Body.Content {
				properties := content.Schema.Properties
				if name, ok := strings.CutPrefix(content.Schema.Ref, "#/components/schemas/"); ok {
					properties = contract.Components.Schemas[name].Properties
				}
				op.fields = slices.Sorted(maps.Keys(properties))
			}
			all = append(all, op)
		}
	}
	// Reads first, and removals last.
	order := []string{"GET", "POST", "PUT", "DELETE"}
	slices.SortFunc(all, func(a, b operation) int {
		if a.Method != b.Method {
			return slices.Index(order, a.Method) - slices.Index(order, b.Method)
		}
		return strings.Compare(a.Path, b.Path)
	})
	return all
}

// things are the IDs of what a project holds, by kind.
type things map[string]string

// parameterKinds says what a parameter names. Those of the last line name nothing that
// belongs to a project. A new one has to go somewhere.
var parameterKinds = func() map[string]string {
	kinds := map[string]string{}
	for kind, names := range map[string]string{
		"key":         "projectIdOrKey projectKeyOrId projectKey",
		"project":     "projectId currentProjectId projectIds",
		"issueKey":    "issueIdOrKey issueKey currentIssueKey",
		"issue":       "issueId",
		"epicKey":     "epicIdOrKey",
		"board":       "boardId",
		"sprint":      "sprintId",
		"quickFilter": "quickFilterId",
		"filter":      "filterId",
		"dashboard":   "dashboardId",
		"gadget":      "gadgetId itemId",
		"version":     "moveIssuesTo",
		"comment":     "commentId",
		"":            "accountId buildNumber clientId contextId deliveryId deploymentSequenceNumber entityId entityType environmentId fieldId groupId idOrKey idOrName issueLinkTypeId issueSecuritySchemeId issueType issueTypeId issueTypeSchemeId issueTypeScreenSchemeId levelId memberId notificationId notificationSchemeId optionId owningObjectId permissionId pipelineId pos projectTypeKey propertyKey providerId repositoryId schemeId screenId screenSchemeId statusId tabId taskId token tokenId type workflowId workflowSchemeId",
	} {
		for _, name := range strings.Fields(names) {
			kinds[name] = kind
		}
	}
	return kinds
}()

// after says what an `id` or `linkId` names, by the part of the path before it.
var after = map[string]string{
	"version": "version", "component": "component", "filter": "filter", "dashboard": "dashboard", "comment": "comment", "worklog": "worklog",
	"rule": "rule", "content": "attachment", "thumbnail": "attachment", "attachment": "attachment", "issueLink": "link", "remotelink": "remoteLink",
	"queue": "", "webhook": "", "field": "", "fields": "", "role": "", "option": "", "priority": "", "resolution": "", "securitylevel": "", "issuetype": "",
	"workflow": "", "workflowscheme": "", "notificationscheme": "", "fieldschemes": "", "issuesecurityschemes": "", "customFieldOption": "", "devices": "", "notifications": "", "level": "",
	"avatar": "", "projectCategory": "",
}

var parameter = regexp.MustCompile(`\{\w+\}`)

// request fills in an operation's path and one parameter of its query.
func (op operation) request(t *testing.T, ids things, query string) string {
	t.Helper()
	value := func(kind string) string {
		if kind == "" {
			return "1"
		}
		return ids[kind]
	}
	path := op.Path
	for {
		at := parameter.FindStringIndex(path)
		if at == nil {
			break
		}
		name := path[at[0]+1 : at[1]-1]
		before := strings.Split(strings.TrimSuffix(path[:at[0]], "/"), "/")
		kind, known := parameterKinds[name]
		if name == "id" || name == "linkId" {
			kind, known = after[before[len(before)-1]]
		}
		if !known {
			t.Fatalf("say in parameterKinds or after what %s names in %s", name, op.Path)
		}
		path = path[:at[0]] + value(kind) + path[at[1]:]
	}
	if query != "" {
		path += "?" + url.Values{query: {ids[parameterKinds[query]]}}.Encode()
	}
	return path
}

// queries are the parameters that name something in a project, and "" for none.
func (op operation) queries() []string {
	names := []string{""}
	for _, p := range op.Parameters {
		if p.In == "query" && parameterKinds[p.Name] != "" {
			names = append(names, p.Name)
		}
	}
	return names
}

// ask sends a request and returns the answer without times.
func (c *client) ask(method, path, body string) (int, string) {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, c.site.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	client := *c.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, times.ReplaceAllString(string(data), "TIME")
}

var times = regexp.MustCompile(`\d{4}-\d\d-\d\dT[\d:.]+(Z|[+-]\d{4})?|\b1\d{12}\b`)

// without replaces the IDs in an answer, which repeats some of the request.
func (ids things) without(answer string) string {
	values := []string{}
	for _, value := range ids {
		values = append(values, value)
	}
	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
	for _, value := range values {
		answer = regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(value)+`\b`).ReplaceAllString(answer, "ID")
	}
	return answer
}

// farIDs starts all IDs high, so that none looks like another number.
func farIDs(s *site) {
	s.t.Helper()
	if _, err := s.db.Exec(s.t.Context(), `DO $$ DECLARE r record; n bigint := 700000; BEGIN
		FOR r IN SELECT schemaname, sequencename FROM pg_sequences ORDER BY 1, 2 LOOP
			PERFORM setval(format('%I.%I', r.schemaname, r.sequencename), n); n := n + 1000;
		END LOOP; END $$`); err != nil {
		s.t.Fatal(err)
	}
}

// fillIssues adds an epic and issues with one of each thing. more goes into
// their fields.
func fillIssues(c *client, key, more string) things {
	c.site.t.Helper()
	issue := func(kind, more string) (string, string) {
		made := c.want(201, "POST", issuePath, fmt.Sprintf(`{"fields":{"project":{"key":%q},"issuetype":{"name":%q},"summary":"Whisper"%s}}`, key, kind, more))
		return made.at("id").(string), made.at("key").(string)
	}
	ids := things{}
	ids["epic"], ids["epicKey"] = issue("Epic", more)
	ids["issue"], ids["issueKey"] = issue("Task", more+`,"parent":{"key":"`+ids["epicKey"]+`"}`)
	_, ids["otherKey"] = issue("Task", more)
	one := issuePath + "/" + ids["issueKey"]
	ids["comment"] = c.want(201, "POST", one+"/comment", `{"body":`+whispered+`}`).at("id").(string)
	ids["worklog"] = c.want(201, "POST", one+"/worklog", `{"timeSpentSeconds":3600,"started":"2026-12-01T10:00:00.000+0000"}`).at("id").(string)
	ids["attachment"] = c.want(200, "POST", one+"/attachments", form("whisper.txt", "text/plain", "x")).at(0, "id").(string)
	c.want(201, "POST", "/rest/api/3/issueLink", `{"type":{"name":"Blocks"},"inwardIssue":{"key":"`+ids["issueKey"]+`"},"outwardIssue":{"key":"`+ids["otherKey"]+`"}}`)
	ids["link"] = c.want(200, "GET", one, "").at("fields", "issuelinks", 0, "id").(string)
	ids["remoteLink"] = number(c.want(201, "POST", one+"/remotelink", `{"object":{"url":"https://example.com","title":"Whisper"}}`).at("id"))
	return ids
}

const whispered = `{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"Whisper"}]}]}`

// number is an ID as text, also if the answer has it as a number.
func number(value any) string {
	if n, ok := value.(float64); ok {
		return strconv.FormatInt(int64(n), 10)
	}
	return fmt.Sprint(value)
}

// fillProject adds a project with one of each thing.
func fillProject(c *client, key string) things {
	c.site.t.Helper()
	project := number(c.want(201, "POST", "/rest/api/3/project", fmt.Sprintf(`{"key":%q,"name":"%s things"}`, key, key)).at("id"))
	ids := fillIssues(c, key, "")
	ids["key"], ids["project"] = key, project
	ids["version"] = c.want(201, "POST", "/rest/api/3/version", `{"name":"Nine","projectId":`+project+`}`).at("id").(string)
	ids["component"] = c.want(201, "POST", "/rest/api/3/component", fmt.Sprintf(`{"name":"Part","project":%q}`, key)).at("id").(string)
	ids["board"] = number(c.want(200, "GET", "/rest/agile/1.0/board?projectKeyOrId="+key, "").at("values", 0, "id"))
	ids["sprint"] = number(c.want(201, "POST", "/rest/agile/1.0/sprint", `{"name":"Dash","originBoardId":`+ids["board"]+`}`).at("id"))
	ids["quickFilter"] = number(c.want(201, "POST", "/rest/gidora/1/board/"+ids["board"]+"/quickfilter", `{"name":"Quick","jql":"labels = x"}`).at("id"))
	ids["filter"] = c.want(200, "POST", "/rest/api/3/filter", `{"name":"Filter `+key+`","jql":"project = `+key+`"}`).at("id").(string)
	ids["dashboard"] = c.want(200, "POST", "/rest/api/3/dashboard", `{"name":"Board `+key+`","sharePermissions":[],"editPermissions":[]}`).at("id").(string)
	ids["gadget"] = number(c.want(200, "POST", "/rest/api/3/dashboard/"+ids["dashboard"]+"/gadget", `{"moduleKey":"gidora:my-issues"}`).at("id"))
	ids["rule"] = c.want(201, "POST", "/rest/gidora/1/project/"+key+"/rule", `{"name":"Rule","event":"created","jql":"","actions":[{"ruleKey":"gidora:comment","parameters":{"text":"x"}}]}`).at("id").(string)
	return ids
}

// missing has an ID of nothing for each of these kinds, and the rest as it is.
func (ids things) missing(key string, kinds ...string) things {
	out := things{}
	for kind, id := range ids {
		out[kind] = id
		if slices.Contains(kinds, kind) {
			out[kind] = fmt.Sprint(99000000 + slices.Index(kinds, kind))
		}
	}
	for i, kind := range []string{"issueKey", "otherKey", "epicKey"} {
		out[kind] = fmt.Sprintf("%s-%d", key, 990001+i)
	}
	return out
}

func TestEveryOperationNeedsSignIn(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	// Signing in, links from emails, and what the sign-in page shows. A wrong
	// password also gets 401, so signIn isn't among them.
	open := strings.Fields(`getServerInfo getAnnouncement getOidc startOidc finishOidc finishOidcAt finishSignOut getSession signOut resetPassword forgottenPassword stopEmails
		getDynamicWebhooksForApp registerDynamicWebhooks deleteWebhookById getFailedWebhooks refreshWebhooks
		getAllSystemAvatars getAvatarImageByType getAvatarImageByID getAllProjectTypes getProjectTypeByKey`)
	for _, op := range operations(t) {
		ids := things{}
		for _, kind := range parameterKinds {
			ids[kind] = "1"
		}
		for _, kind := range after {
			ids[kind] = "1"
		}
		body := ""
		if op.Method != "GET" {
			body = "{}"
		}
		status, answer := s.anonymous().ask(op.Method, op.request(t, ids, ""), body)
		if (status == 401) == slices.Contains(open, op.ID) {
			t.Errorf("%s (%s %s) = %d %.200s for a stranger", op.ID, op.Method, op.Path, status, answer)
		}
	}
}

// compare asks for hidden and for missing things, and wants the same answer.
func compare(t *testing.T, c *client, hidden, missing things) {
	t.Helper()
	try := func(method, path, other, body, otherBody string) {
		t.Helper()
		status, answer := c.ask(method, path, body)
		want, wanted := c.ask(method, other, otherBody)
		answer, wanted = hidden.without(answer), missing.without(wanted)
		if status != want || answer != wanted || status >= 500 {
			t.Errorf("%s %s %s = %d %.300s\nfor something missing: %d %.300s", method, path, body, status, answer, want, wanted)
		}
	}
	for _, op := range operations(t) {
		if op.Path == "/rest/gidora/1/news" || strings.HasSuffix(op.Path, "/session") {
			continue
		}
		for _, query := range op.queries() {
			path, other := op.request(t, hidden, query), op.request(t, missing, query)
			if path == other {
				continue
			}
			body := ""
			if op.Method != "GET" {
				body = "{}"
			}
			try(op.Method, path, other, body, body)
		}
	}
	// Requests that are right except for what they name.
	fill := func(text string, ids things) string {
		return regexp.MustCompile(`@(\w+)`).ReplaceAllStringFunc(text, func(name string) string { return ids[name[1:]] })
	}
	for _, line := range strings.Split(strings.TrimSpace(`
		POST /rest/api/3/issue/@issueKey/comment {"body":DOC}
		PUT /rest/api/3/issue/@issueKey/comment/@comment {"body":DOC}
		PUT /rest/api/3/issue/DEMO-1/comment/@comment {"body":DOC}
		POST /rest/api/3/issue/@issueKey/worklog {"timeSpentSeconds":60,"started":"2026-12-01T10:00:00.000+0000"}
		PUT /rest/api/3/issue/DEMO-1/worklog/@worklog {"timeSpentSeconds":60}
		POST /rest/api/3/issue/@issueKey/transitions {"transition":{"id":"2"}}
		PUT /rest/api/3/issue/@issueKey {"fields":{"summary":"Mine"}}
		PUT /rest/api/3/issue/DEMO-1 {"fields":{"parent":{"key":"@epicKey"}}}
		POST /rest/api/3/issueLink {"type":{"name":"Blocks"},"inwardIssue":{"key":"DEMO-1"},"outwardIssue":{"key":"@issueKey"}}
		POST /rest/api/3/issue/bulkfetch {"issueIdsOrKeys":["@issueKey","@issue"]}
		POST /rest/api/3/changelog/bulkfetch {"issueIdsOrKeys":["@issueKey"]}
		POST /rest/api/3/comment/list {"ids":[@comment]}
		POST /rest/api/3/worklog/list {"ids":[@worklog]}
		POST /rest/api/3/permissions/check {"projectPermissions":[{"permissions":["BROWSE_PROJECTS"],"projects":[@project],"issues":[@issue]}]}
		POST /rest/api/3/search/jql {"jql":"key = @issueKey"}
		POST /rest/api/3/search/jql {"jql":"parent = @epicKey"}
		POST /rest/api/3/search/approximate-count {"jql":"issue in linkedIssues(@issueKey)"}
		POST /rest/api/3/jql/match {"issueIds":[@issue],"jqls":["key = @issueKey",""]}
		PUT /rest/agile/1.0/issue/rank {"issues":["DEMO-1"],"rankBeforeIssue":"@issueKey"}
		POST /rest/agile/1.0/sprint/@sprint/issue {"issues":["@issueKey"]}
		POST /rest/agile/1.0/epic/@epicKey/issue {"issues":["DEMO-1"]}
		POST /rest/agile/1.0/backlog/issue {"issues":["@issueKey"]}
		GET /rest/api/3/issue/picker?query=Whisper&currentIssueKey=@issueKey`), "\n") {
		part := strings.SplitN(strings.TrimSpace(strings.ReplaceAll(line, "DOC", whispered)), " ", 3)
		part = append(part, "")
		try(part[0], fill(part[1], hidden), fill(part[1], missing), fill(part[2], hidden), fill(part[2], missing))
	}
}

func TestHiddenProjectLooksMissing(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	farIDs(s)
	mei.want(201, "POST", issuePath, newIssueBody("Mine"))
	hidden := fillProject(ada, "HUSH")
	missing := hidden.missing("GONE", "project", "issue", "epic", "comment", "worklog", "attachment", "link", "remoteLink", "version", "component", "board", "sprint", "quickFilter", "filter", "dashboard", "gadget", "rule")
	missing["key"] = "GONE"
	before := everythingOf(ada, hidden)
	compare(t, mei, hidden, missing)
	compare(t, noam, hidden, missing)
	unchanged(t, before, everythingOf(ada, hidden))
}

func TestHiddenIssueLooksMissing(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("Mine"))
	farIDs(s)
	shared := fillProject(ada, "OPEN")
	ada.want(204, "PUT", "/rest/gidora/1/project/OPEN/member/"+s.mei, "")
	level := ada.want(201, "POST", securityPath, `{"name":"Private","levels":[{"name":"Secret","members":[{"type":"user","parameter":"`+s.ada+`"}]}]}`).at("id").(string)
	ada.want(204, "PUT", saveSecurity, `{"project":"OPEN","schemeId":`+level+`,"previous":0,"version":0}`)
	level = ada.want(200, "GET", securityPath+"/"+level, "").at("levels", 0, "id").(string)

	// Counts, reports and lists don't show that there are more issues.
	before := everythingOf(mei, shared)
	hidden := fillIssues(ada, "OPEN", `,"labels":["hush"],"security":{"id":"`+level+`"},"fixVersions":[{"id":"`+shared["version"]+`"}],"components":[{"id":"`+shared["component"]+`"}]`)
	ada.want(204, "POST", "/rest/agile/1.0/sprint/"+shared["sprint"]+"/issue", `{"issues":["`+hidden["issueKey"]+`"]}`)
	ada.want(201, "POST", "/rest/api/3/issueLink", `{"type":{"name":"Blocks"},"inwardIssue":{"key":"`+hidden["issueKey"]+`"},"outwardIssue":{"key":"`+shared["issueKey"]+`"}}`)
	now := everythingOf(mei, shared)
	// The space that a project's files take is for its administrators.
	delete(before, "getProjectFileUse")
	delete(now, "getProjectFileUse")
	unchanged(t, before, now)

	for kind, id := range shared {
		if hidden[kind] == "" {
			hidden[kind] = id
		}
	}
	secret := everythingOf(ada, hidden)
	compare(t, mei, hidden, hidden.missing("OPEN", "issue", "epic", "comment", "worklog", "attachment", "link", "remoteLink"))
	unchanged(t, secret, everythingOf(ada, hidden))
}

// everythingOf reads all that someone can about these things.
func everythingOf(c *client, ids things) map[string]string {
	c.site.t.Helper()
	out := map[string]string{}
	for _, op := range operations(c.site.t) {
		// Reading a project puts it among the reader's recent ones.
		if op.Method != "GET" || op.Path == "/rest/gidora/1/news" || strings.Contains(op.Path, "/oidc") || op.ID == "getRecent" {
			continue
		}
		for _, query := range op.queries() {
			status, answer := c.ask("GET", op.request(c.site.t, ids, query), "")
			if status >= 500 {
				c.site.t.Errorf("%s = %d", op.ID, status)
			}
			out[strings.TrimSpace(op.ID+" "+query)] = answer
		}
	}
	return out
}

func unchanged(t *testing.T, before, now map[string]string) {
	t.Helper()
	for name, answer := range before {
		if now[name] != answer {
			t.Errorf("%s changed from\n%.600s\nto\n%.600s", name, answer, now[name])
		}
	}
}

// Whatever arrives, the answer is never that something went wrong on the server.
func TestHostileInput(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ids := fillProject(ada, "OPEN")
	texts := []string{"\x00", "\xff", "9223372036854775807", "2147483648", "-1", "1e400", "\\%_'\"", strings.Repeat("x", 5000), "9999-12-31", "0001-01-01T00:00:00.000+0000"}
	values := []string{"null", "[]", "[null]", "{}", `{"id":null}`, `"\u0000"`, `"\ud800"`, `["\u0000"]`, `{"\u0000":"\u0000"}`, `{"id":"\u0000"}`, "1e308", "9223372036854775807", "-1", "true", `""`, `"99999-01-01"`, `"` + strings.Repeat("x", 70000) + `"`}
	bodies := []string{"", "null", "[]", "[null]", "0", "{", "\xff", "1e999999", strings.Repeat("[", 9000) + strings.Repeat("]", 9000), strings.Repeat(`{"a":`, 9000) + "1" + strings.Repeat("}", 9000), `{"a":1e999999}`}
	try := func(method, path, body string) {
		status, answer := ada.ask(method, path, body)
		if status == 401 {
			ada = ada.site.signIn("ada@example.com")
		} else if status >= 500 {
			t.Errorf("%s %.200s %.200s = %d %s", method, path, body, status, answer)
		}
	}
	turn := 0
	// A different one each time, so that all of them reach each kind of code.
	next := func(all []string) string {
		turn++
		return all[turn%len(all)]
	}
	for _, op := range operations(t) {
		// Many wrong passwords lock the account for a while.
		if op.Path == "/rest/gidora/1/news" || strings.Contains(op.Path, "/oidc") || strings.HasSuffix(op.Path, "/session") || strings.HasSuffix(op.Path, "/password") {
			continue
		}
		whole := op.request(t, ids, "")
		for range 4 * strings.Count(op.Path, "{") {
			// The path has been filled in from the start, so change one of its parts.
			parts, names := strings.Split(whole, "/"), strings.Split(op.Path, "/")
			for {
				at := turn % len(parts)
				turn++
				if strings.HasPrefix(names[at], "{") {
					parts[at] = url.PathEscape(next(texts))
					break
				}
			}
			try(op.Method, strings.Join(parts, "/"), "{}")
		}
		for _, p := range op.Parameters {
			for range 4 {
				if p.In == "query" {
					try(op.Method, whole+"?"+url.QueryEscape(p.Name)+"="+url.QueryEscape(next(texts)), "{}")
				}
			}
		}
		if op.Method == "GET" {
			continue
		}
		for range 4 {
			try(op.Method, whole, next(bodies))
		}
		for _, field := range op.fields {
			for range 3 {
				try(op.Method, whole, fmt.Sprintf(`{%q:%s}`, field, next(values)))
			}
		}
	}
}
