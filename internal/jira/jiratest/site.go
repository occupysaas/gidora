// Package jiratest serves two made-up Jira Cloud projects, SHOP and DEMO.
package jiratest

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
)

type Site struct {
	Extended   bool
	ExtraFiles []map[string]any
	// One entry per request: HTTP status, drop, redirect, broken or empty for success.
	Failures                  []string
	Redirect                  string
	Requests, CommentRequests atomic.Int64
}

type object = map[string]any

var ada = object{"accountId": "ada", "displayName": "Ada Bello", "emailAddress": "ada@example.com", "active": true}
var mei = object{"accountId": "mei", "displayName": "=Mei Tanaka", "active": false}
var noam = object{"accountId": "noam", "displayName": "Noam Levy", "emailAddress": "noam@example.com", "active": true}
var todo = object{"id": "70", "name": "To Do", "statusCategory": object{"key": "new"}}
var done = object{"id": "71", "name": "Shipped", "statusCategory": object{"key": "done"}}

const date = "2026-12-25T12:00:00.000+0000"

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := s.Requests.Add(1) - 1
	if n < int64(len(s.Failures)) {
		f := s.Failures[n]
		switch f {
		case "drop":
			panic(http.ErrAbortHandler)
		case "redirect":
			http.Redirect(w, r, s.Redirect, 302)
			return
		case "broken":
			_, _ = w.Write([]byte("{"))
			return
		case "":
		default:
			code, _ := strconv.Atoi(f)
			w.Header().Set("Retry-After", "0")
			http.Error(w, "private ada@example.com", code)
			return
		}
	}
	if _, _, ok := r.BasicAuth(); !ok {
		w.WriteHeader(401)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/rest/api/3/")
	post := path == "changelog/bulkfetch" || path == "search/approximate-count"
	if post && r.Method != "POST" || !post && r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	q := r.URL.Query()
	start, _ := strconv.Atoi(q.Get("startAt"))
	send := func(v any) { w.Header().Set("Content-Type", "application/json"); _ = json.NewEncoder(w).Encode(v) }
	page := func(values ...object) {
		if start < 0 || start > len(values) {
			w.WriteHeader(400)
			return
		}
		end := min(start+1, len(values))
		send(object{"values": values[start:end], "total": len(values), "startAt": start, "maxResults": 1, "isLast": end == len(values)})
	}
	shop := object{"key": "SHOP", "id": "10", "name": "Shop", "description": "A made-up shop", "lead": ada}
	demo := object{"key": "DEMO", "id": "20", "name": "Demo", "lead": ada}
	switch path {
	case "attachment/content/101", "attachment/content/201":
		_, _ = w.Write([]byte("notes"))
	case "attachment/content/103", "attachment/content/203":
		_, _ = w.Write([]byte(strings.Repeat("a", 512<<10) + "end"))
	case "attachment/content/104", "attachment/content/204":
		w.WriteHeader(200)
	case "issue/SHOP-1/watchers", "issue/DEMO-1/watchers", "issue/SHOP-3/watchers", "issue/DEMO-3/watchers":
		send(object{"watchCount": 1, "watchers": []object{noam}})
	case "issue/SHOP-1/votes", "issue/DEMO-1/votes":
		send(object{"votes": 2, "voters": []object{noam, mei}})
	case "issue/SHOP-1/worklog", "issue/DEMO-1/worklog":
		logs := []object{
			{"author": mei, "updateAuthor": ada, "created": date, "updated": "2026-12-26T12:00:00Z", "started": "2026-12-24T09:00:00.000+0200", "timeSpentSeconds": 5400, "comment": comments(0)["comments"].([]object)[0]["body"]},
			{"author": noam, "created": date, "updated": date, "started": date, "timeSpentSeconds": 60},
			{"author": noam, "created": date, "updated": date, "started": date, "timeSpentSeconds": 120, "visibility": object{"type": "role", "value": "Members"}},
		}
		send(object{"startAt": start, "total": len(logs), "maxResults": 2, "worklogs": logs[min(start, len(logs)):min(start+2, len(logs))]})
	case "issue/SHOP-1/remotelink", "issue/DEMO-1/remotelink":
		page := object{"url": "https://example.com/plan", "title": "The plan"}
		send([]object{
			{"id": 1, "self": "https://example.com/1", "globalId": "plan", "relationship": "described by", "object": page},
			{"id": 2, "globalId": "plan", "object": page},
			{"id": 3, "object": object{"url": "https://example.com/two", "title": "Two\nlines", "icon": object{"url16x16": "icon.png"}}},
			{"id": 4, "object": object{"url": "javascript:alert(1)", "title": "Bad"}},
		})
	case "issue/SHOP-3/remotelink":
		send([]object{})
	case "issue/DEMO-3/remotelink":
		w.WriteHeader(403)
	case "serverInfo":
		send(object{"deploymentType": "Cloud"})
	case "myself":
		send(ada)
	case "project/search":
		page(shop, demo)
	case "project/SHOP":
		send(shop)
	case "project/DEMO":
		send(demo)
	case "project/SHOP/statuses", "project/DEMO/statuses":
		statuses := []object{todo, done}
		if s.Extended {
			statuses = statuses[:1]
		}
		send([]object{{"name": "Epic", "statuses": statuses}, {"name": "Sub-task", "statuses": []object{todo}}})
	case "project/SHOP/roledetails", "project/DEMO/roledetails":
		send([]object{{"id": 1, "name": "Members"}})
	case "project/SHOP/role/1", "project/DEMO/role/1":
		send(object{"actors": []object{{"displayName": "Noam Levy", "actorUser": object{"accountId": "noam"}}, {"displayName": "Chat", "actorUser": object{"accountId": "chat"}}, {"actorGroup": object{"name": "team"}}}})
	case "user/bulk":
		var found []object
		for _, id := range q["accountId"] {
			found = append(found, object{"accountId": id, "accountType": map[bool]string{true: "app", false: "atlassian"}[id == "chat"]})
		}
		page(found...)
	case "field":
		const prefix = "com.atlassian.jira.plugin.system.customfieldtypes:"
		var defs []object
		for n, f := range [][2]string{
			{"Size", "float"}, {"Shade", "radiobuttons"}, {"Styles", "multicheckboxes"},
			{"When", "datetime"}, {"Earlier", "textfield"}, {"Review", "textarea"},
			{"Owner", "userpicker"}, {"Helpers", "multiuserpicker"}, {"Day", "datepicker"},
			{"Unused", "select"}, {"Place", "cascadingselect"},
		} {
			defs = append(defs, object{"id": "customfield_" + strconv.Itoa(n+1), "name": f[0], "schema": object{"custom": prefix + f[1]}})
		}
		send(append(defs, object{"id": "customfield_42", "name": "Iteration", "schema": object{"custom": "com.pyxis.greenhopper.jira:gh-sprint"}}, object{"id": "customfield_43", "name": "Rank", "schema": object{"custom": "com.pyxis.greenhopper.jira:gh-lexo-rank"}},
			object{"id": "customfield_44", "name": "Epic Link", "schema": object{"custom": "com.pyxis.greenhopper.jira:gh-epic-link"}},
			object{"id": "customfield_45", "name": "Issue color", "schema": object{"custom": "com.pyxis.greenhopper.jira:jsw-issue-color"}}))
	case "search/approximate-count":
		send(object{"count": 2})
	case "search/jql":
		key := "SHOP"
		if strings.Contains(q.Get("jql"), "DEMO") {
			key = "DEMO"
		}
		if q.Get("fields") != "*all" || !strings.Contains(strings.ToLower(q.Get("jql")), "order by key") {
			w.WriteHeader(400)
			return
		}
		if q.Get("nextPageToken") == "" {
			send(object{"issues": []object{s.issue(key, 1)}, "nextPageToken": "last", "isLast": false})
		} else {
			send(object{"issues": []object{s.issue(key, 3)}, "isLast": true})
		}
	case "issue/SHOP-1/comment", "issue/DEMO-1/comment":
		s.CommentRequests.Add(1)
		result := comments(start)
		if s.Extended && start == 0 {
			result["comments"].([]object)[0]["updated"] = "2026-12-26T12:00:00Z"
		}
		send(result)
	case "changelog/bulkfetch":
		var req struct {
			IssueIDsOrKeys []string
			NextPageToken  string
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.IssueIDsOrKeys) != 1 {
			w.WriteHeader(400)
			return
		}
		id := req.IssueIDsOrKeys[0]
		logs := []object{}
		result := object{}
		if strings.HasSuffix(id, "1") {
			first, last := 0, 100
			if req.NextPageToken == "" {
				result["nextPageToken"] = "more"
			} else {
				first, last = 100, 101
			}
			for i := first; i < last; i++ {
				logs = append(logs, object{"id": strconv.Itoa(i + 1), "created": 1798200000000 + i, "author": noam, "items": []object{{"fieldId": "summary", "field": "summary", "toString": "Updated"}, {"fieldId": "components"}}})
			}
		}
		if s.Extended && strings.HasSuffix(id, "3") {
			items := []object{
				{"fieldId": "status", "from": "70", "fromString": "To Do", "to": "71", "toString": "Shipped"},
				{"fieldId": "description", "toString": "hidden"},
				{"field": "Attachment", "to": id, "toString": "readme.txt"},
				{"fieldId": "attachment", "from": "99", "fromString": "gone.txt"},
				{"fieldId": "customfield_2", "fromString": "blue", "toString": "Red"},
				{"fieldId": "customfield_5", "fromString": "Past"},
				{"fieldId": "customfield_4", "from": "2026-12-25T13:30:00.000+0100", "fromString": "25/Dec/26 1:30 PM", "toString": "26/Dec/26 1:30 PM"},
			}
			logs = append(logs, object{"created": date, "author": ada, "items": items}, object{"created": date, "items": []object{{"fieldId": "components"}}})
		}
		result["issueChangeLogs"] = []object{{"issueId": id, "changeHistories": logs}}
		send(result)
	case "/rest/agile/1.0/board":
		page(object{"id": 1, "type": "scrum"}, object{"id": 2, "type": "kanban"}, object{"id": 3, "type": "scrum"})
	case "/rest/agile/1.0/board/1/sprint":
		page(object{"id": 5, "name": "Past", "state": "closed", "endDate": date}, object{"id": 6, "name": "Earlier", "state": "active", "startDate": date})
	case "/rest/agile/1.0/board/3/sprint":
		page(object{"id": 6, "name": "Earlier", "state": "active", "startDate": date}, object{"id": 7, "name": "Current", "state": "active", "startDate": "2026-12-26T12:00:00Z"}, object{"id": 8, "name": "Next", "state": "future"})
	default:
		w.WriteHeader(404)
	}
}

func comments(start int) object {
	c := object{"id": strconv.Itoa(start + 1), "author": mei, "created": date, "updated": date, "body": object{"type": "doc", "version": 1, "content": []object{{"type": "paragraph", "content": []object{{"type": "text", "text": "Ready"}}}}}}
	if start == 1 {
		c["visibility"] = object{"type": "role", "value": "Members"}
	}
	return object{"startAt": start, "total": 2, "maxResults": 1, "comments": []object{c}}
}

func (s *Site) issue(key string, n int) object {
	id := "10"
	if key == "DEMO" {
		id = "20"
	}
	number := strconv.Itoa(n)
	f := object{"summary": "Fix the cart", "created": date, "updated": date, "reporter": ada, "priority": object{"name": "High"}, "status": todo, "comment": object{"total": 0, "comments": []object{}}, "customfield_43": "0|i" + number + ":"}
	if n == 1 {
		mark := object{"type": "link", "attrs": object{"href": "javascript:void(0)"}}
		f["description"] = object{"type": "doc", "version": 1, "content": []object{{"type": "paragraph", "content": []object{{"type": "text", "text": "Review", "marks": []object{mark, mark}}}}}}
		f["issuetype"] = object{"name": "Epic"}
		f["priority"] = object{"name": "Urgent"}
		f["security"] = object{"id": "7"}
		f["customfield_1"] = json.Number("12345.6789012345")
		f["customfield_3"] = []object{{"value": "Bold"}, {"value": "Plain"}, {"value": "BOLD"}}
		f["customfield_4"] = date
		f["customfield_11"] = object{"value": "Shop"}
		f["customfield_44"], f["customfield_45"] = key+"-3", "purple"
		f["customfield_42"] = []object{{"id": 5}, {"id": 6}, {"id": 7}}
		f["customfield_2"] = object{"value": "Blue"}
		f["comment"] = comments(0)
		files := []object{{"id": id + number, "filename": "notes.txt", "size": 5, "author": ada, "created": date}}
		f["attachment"] = append(files, s.ExtraFiles...)
		f["watches"] = object{"watchCount": 1}
		f["components"] = []object{{"name": "Cart"}}
		f["versions"] = []object{{"name": "Two "}, {"name": "One", "description": "The first", "releaseDate": "2026-12-01", "released": true}}
		f["fixVersions"] = []object{{"name": "two"}, {"name": "Never", "releaseDate": "soon", "archived": true}}
		// The two projects are linked, and each end says so.
		link := object{"id": "1", "type": object{"name": "blocks", "inward": "is blocked by", "outward": "blocks"}}
		if key == "SHOP" {
			link["outwardIssue"] = object{"id": "201", "key": "DEMO-1"}
		} else {
			link["inwardIssue"] = object{"id": "101", "key": "SHOP-1"}
		}
		f["issuelinks"] = []object{link}
		f["worklog"] = object{"total": 3}
		f["timetracking"] = object{"originalEstimateSeconds": 7200, "remainingEstimateSeconds": 0}
		f["votes"] = object{"votes": 2}
	} else {
		f["issuetype"] = object{"name": "Sub-task", "subtask": true}
		f["customfield_42"] = []object{{"id": 5}, {"id": 5}}
		if key == "DEMO" {
			f["customfield_42"] = []object{{"id": 5}, {"id": 8}, {"id": 6}}
		}
		f["customfield_2"] = object{"value": "Red"}
		f["parent"] = object{"id": id + "1", "key": key + "-1", "fields": object{"issuetype": object{"name": "Epic", "hierarchyLevel": 1}}}
		f["status"] = done
		f["resolution"] = object{"name": "Fixed"}
	}
	if s.Extended {
		f["assignee"] = noam
		f["labels"] = []string{"two words", "two-words"}
		f["duedate"] = "2027-01-31"
		if n == 1 {
			nodes := f["description"].(object)["content"].([]object)[0]
			nodes["content"] = append(nodes["content"].([]object), object{"type": "mention", "attrs": object{"id": "ada"}}, object{"type": "unknown"})
		} else {
			f["description"] = object{"type": "doc", "version": 1, "content": []object{{"type": "text", "text": strings.Repeat("א", 33000)}}}
			f["comment"] = object{"total": 1, "comments": []object{{"jsdPublic": false, "body": "private text"}}}
			f["customfield_6"] = f["description"]
			f["customfield_7"] = ada
			f["customfield_8"] = []object{noam, ada}
			f["customfield_9"] = "2026-12-25"
			delete(f, "reporter")
			f["attachment"] = []object{
				{"id": id + number, "filename": "../read\u202eme.txt", "size": 512<<10 + 3, "author": noam, "created": date, "mimeType": "text/plain"},
				{"id": id + "4", "filename": "empty", "size": 0, "author": ada, "created": date},
			}
			f["watches"] = object{"watchCount": 1}
		}
	}
	return object{"key": key + "-" + number, "id": id + number, "fields": f}
}
