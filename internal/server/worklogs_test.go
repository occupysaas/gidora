package server

import (
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/issues"
)

const logsPath = oneIssue + "/worklog"

func TestLogWork(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Hours"))
	noam.want(404, "GET", logsPath, "")
	noam.want(404, "POST", logsPath, `{"timeSpent":"1h"}`)
	ada.want(400, "PUT", oneIssue, `{"fields":{"timetracking":{"originalEstimate":"-1h"}}}`)
	ada.want(204, "PUT", oneIssue, `{"fields":{"timetracking":{"originalEstimate":"2w 3d 4h 30m","remainingEstimate":"2h"}}}`)
	for _, bad := range []string{`{"timeSpent":"1x"}`, `{"timeSpentSeconds":0}`, `{"timeSpent":"1m","comment":"text"}`, `{"timeSpent":"1m","visibility":{"type":"group","value":"x\u0000"}}`} {
		mei.want(400, "POST", logsPath, bad)
	}
	id := mei.want(201, "POST", logsPath, `{"timeSpent":"1h"}`).at("id").(string)
	check := func(spent, left float64) {
		got := ada.want(200, "GET", oneIssue, "")
		equal(t, "original", got.at("fields", "timetracking", "originalEstimateSeconds"), 390600.0)
		equal(t, "spent", got.at("fields", "timetracking", "timeSpentSeconds"), spent)
		equal(t, "left", got.at("fields", "timetracking", "remainingEstimateSeconds"), left)
	}
	check(3600, 3600)
	mei.want(200, "PUT", logsPath+"/"+id, `{"timeSpentSeconds":10800}`)
	check(10800, 0)
	equal(t, "updated", len(mei.want(200, "GET", restPath+"/worklog/updated?since=0", "").at("values").([]any)), 1)
	mei.want(204, "DELETE", logsPath+"/"+id+"?adjustEstimate=manual&increaseBy=30m", "")
	check(0, 1800)
	mei.want(404, "GET", logsPath+"/"+id, "")
	equal(t, "deleted", len(mei.want(200, "GET", restPath+"/worklog/deleted?since=0", "").at("values").([]any)), 1)
}

func TestLimitedWork(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	allow(l.ada, l.role, "BROWSE_PROJECTS", "WORK_ON_ISSUES", "EDIT_OWN_WORKLOGS", "DELETE_OWN_WORKLOGS")
	l.mei.want(403, "PUT", oneIssue, `{"fields":{"timetracking":{"remainingEstimate":"1h"}}}`)
	id := l.mei.want(201, "POST", logsPath+"?adjustEstimate=new&newEstimate=1d", `{"timeSpent":"30m","visibility":`+quiet+`}`).at("id").(string)
	path := logsPath + "/" + id
	l.lea.want(200, "GET", path, "")
	l.lea.want(403, "DELETE", path, "")
	l.mei.want(200, "PUT", path, `{"timeSpent":"2h"}`)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		l.noam.want(404, method, path, `{"timeSpent":"3h"}`)
	}
	equal(t, "hidden", l.noam.want(200, "GET", logsPath, "").at("total"), 0.0)
	equal(t, "sum", l.noam.want(200, "GET", oneIssue, "").at("fields", "timetracking", "timeSpentSeconds"), 0.0)
	equal(t, "history", l.noam.want(200, "GET", oneIssue+"/changelog", "").at("total"), 0.0)
	equal(t, "ids", len(l.noam.want(200, "POST", restPath+"/worklog/list", `{"ids":[`+id+`]}`).body.([]any)), 0)
	for c, want := range map[*client]float64{l.lea: 1, l.noam: 0} {
		equal(t, "search", c.want(200, "POST", countPath, searchBody("timeSpent >= 1h")).at("count"), want)
	}
}

func TestWorkSearchAndSync(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	allow(l.ada, l.role, "BROWSE_PROJECTS", "WORK_ON_ISSUES", "DELETE_OWN_WORKLOGS")
	l.ada.want(201, "POST", issuePath, newIssueBody("Second"))
	l.noam.want(201, "POST", issuePath+"/DEMO-2/worklog", `{"timeSpent":"10m","started":"2026-01-02T10:00:00Z"}`)
	got := l.mei.want(201, "POST", logsPath, `{"timeSpent":"1d","started":"2026-01-01T10:00:00.000+0000","comment":`+mentioning()+`,"visibility":{"type":"group","value":"Team"}}`)
	equal(t, "started", got.at("started"), "2026-01-01T10:00:00.000+0000")
	if _, err := time.Parse(issues.TimeFormat, got.at("created").(string)); err != nil {
		t.Error(err)
	}
	l.ada.want(201, "POST", issuePath, newIssueBody("Untouched"))
	untouched := l.mei.want(200, "GET", issuePath+"/DEMO-3?fields=timetracking,timespent", "")
	equal(t, "no work", len(untouched.at("fields", "timetracking").(map[string]any)), 0)
	equal(t, "no time", untouched.at("fields", "timespent"), nil)
	id := got.at("id").(string)
	issue := got.at("issueId").(string)
	for c, first := range map[*client]string{l.mei: "DEMO-1", l.lea: "DEMO-2"} {
		search := c.want(200, "POST", searchPath, `{"jql":"ORDER BY timeSpent DESC","fields":["timespent","timetracking"]}`)
		equal(t, "order", search.at("issues", 0, "key"), first)
		equal(t, "sum", search.at("issues", 0, "fields", "timespent"), search.at("issues", 0, "fields", "timetracking", "timeSpentSeconds"))
		want := 0
		if c == l.mei {
			want = 1
		}
		keys := c.want(200, "POST", "/rest/internal/api/latest/worklog/bulk", `{"requests":[{"issueId":`+issue+`,"worklogId":`+id+`}]}`)
		equal(t, "pairs", len(keys.at("worklogs").([]any)), want)
		equal(t, "sync", len(c.want(200, "GET", restPath+"/worklog/updated?since=0", "").at("values").([]any)), want+1)
		for _, q := range []string{"worklogAuthor = currentUser()", "worklogDate = 2026-01-01", "timeSpent >= 8h"} {
			equal(t, q, c.want(200, "POST", countPath, searchBody(q)).at("count"), float64(want))
		}
	}
	l.ada.want(201, "POST", groupUsers+l.team, person(l.leaID))
	l.lea.want(200, "GET", logsPath+"/"+id, "")
	l.mei.want(204, "DELETE", logsPath+"/"+id, "")
	for c, want := range map[*client]int{l.lea: 1, l.noam: 0} {
		equal(t, "deletion", len(c.want(200, "GET", restPath+"/worklog/deleted?since=0", "").at("values").([]any)), want)
	}
}

func TestWorkConfigurationAndAdjustments(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const options = restPath + "/configuration/timetracking/options"
	const config = `{"workingHoursPerDay":8,"workingDaysPerWeek":5,"defaultUnit":"minute","timeFormat":"pretty"}`
	s.anonymous().want(401, "GET", options, "")
	equal(t, "hours", mei.want(200, "GET", options, "").at("workingHoursPerDay"), 8.0)
	mei.want(403, "PUT", options, config)
	ada.want(400, "PUT", options, `{"workingHoursPerDay":7,"workingDaysPerWeek":5,"defaultUnit":"minute","timeFormat":"pretty"}`)
	ada.want(200, "PUT", options, config)
	ada.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"Plan","timetracking":{"originalEstimate":"1d"}}}`)
	const entry = `{"timeSpent":"1h"}`
	mei.want(400, "POST", logsPath+"?adjustEstimate=new", entry)
	mei.want(400, "POST", logsPath+"?adjustEstimate=manual&reduceBy=-1m", entry)
	mei.want(201, "POST", logsPath+"?adjustEstimate=leave", entry)
	mei.want(201, "POST", logsPath+"?adjustEstimate=manual&reduceBy=30m", entry)
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			code, err := mei.send("POST", logsPath, entry)
			if err != nil {
				t.Error(err)
			}
			codes <- code
		}()
	}
	for range 2 {
		equal(t, "added", <-codes, 201)
	}
	equal(t, "sum", mei.want(200, "GET", oneIssue, "").at("fields", "timetracking", "remainingEstimate"), "5h 30m")
	equal(t, "history", mei.want(200, "GET", oneIssue+"/changelog", "").at("total"), 4.0)
	equal(t, "search", mei.want(200, "POST", countPath, searchBody(`originalEstimate = 1d AND remainingEstimate = "5h 30m"`)).at("count"), 1.0)
}

func TestWorkEvents(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.hook("/work", "worklog_created worklog_updated worklog_deleted", "")
	h.mei.want(201, "POST", issuePath, newIssueBody("One"))
	id := h.mei.want(201, "POST", logsPath, `{"timeSpent":"10m"}`).at("id").(string)
	sent := h.deliver()
	equal(t, "added", kinds(sent), "worklog_created")
	equal(t, "which", sent[0].at(t, "worklog", "id"), id)
	h.mei.want(200, "PUT", logsPath+"/"+id, `{"timeSpent":"20m"}`)
	equal(t, "edited", kinds(h.deliver()), "worklog_updated")
	h.mei.want(204, "DELETE", logsPath+"/"+id, "")
	gone := h.deliver()
	equal(t, "deleted", kinds(gone), "worklog_deleted")
	equal(t, "id only", len(gone[0].at(t, "worklog").(map[string]any)), 1)
}

func TestWorkOnScreens(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const screens = "/rest/gidora/1/screens"
	ada.want(204, "POST", screens, `{"action":"update","version":1,"id":"1","fields":[{"key":"timetracking","create":true,"edit":false,"page":true,"required":true}]}`)
	mei.want(400, "POST", issuePath, newIssueBody("Missing"))
	mei.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"Plan","timetracking":{"remainingEstimate":"1h"}}}`)
	mei.want(400, "PUT", oneIssue, `{"fields":{"timetracking":null}}`)
	mei.want(201, "POST", logsPath, `{"timeSpent":"5m"}`)
	equal(t, "remaining", mei.want(200, "GET", oneIssue, "").at("fields", "timeestimate"), 3300.0)
}
