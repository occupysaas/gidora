package server

import (
	"fmt"
	"strings"
	"testing"
)

const moveIssues = bulkPath + "issues/move"

// carry moves issues to a place like "SHOP,1" and returns the reasons of the failures.
// more is the rest of the group, such as `,"inferStatusDefaults":true`.
func (c *client) carry(place, more string, keys ...string) string {
	c.site.t.Helper()
	task := c.want(201, "POST", moveIssues, `{"targetToSourcesMapping":{"`+place+`":{"issueIdsOrKeys":["`+strings.Join(keys, `","`)+`"]`+more+`}}}`).at("taskId").(string)
	return c.finishMove(task)
}

func (c *client) finishMove(task string) string {
	c.site.t.Helper()
	for range 20 {
		bulkStep(c.site.t, c.site)
		got := c.want(200, "GET", "/rest/api/3/task/"+task, "")
		if got.at("status") == "COMPLETE" {
			return got.texts(got.at("result", "failures"), "reason")
		}
	}
	c.site.t.Fatal("the job didn't end")
	return ""
}

// keyNow returns the key of the issue that a former key leads to.
func (c *client) keyNow(key string) any {
	c.site.t.Helper()
	return c.want(200, "GET", issuePath+"/"+key, "").at("key")
}

func TestMoveIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam := newFamily(t)
	shop := newShop(ada)
	newTask(ada, "SHOP", "Task", "")
	mei.want(400, "POST", moveIssues, `{"targetToSourcesMapping":{"SHOP,1":{"issueIdsOrKeys":["DEMO-5"]}}}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+s.mei, "")
	comment := addComment(mei, "DEMO-2", "Hello")
	file := mei.addFile("DEMO-3", "a.txt", "a")
	mei.want(201, "POST", "/rest/api/3/issueLink", `{"type":{"name":"Blocks"},"inwardIssue":{"key":"DEMO-5"},"outwardIssue":{"key":"DEMO-2"}}`)
	id := mei.want(200, "GET", issuePath+"/DEMO-2", "").at("id")

	// The story brings its sub-tasks and leaves its epic.
	equal(t, "moved", mei.carry(shop+",3", "", "DEMO-2"), "")
	for old, now := range map[string]string{"DEMO-2": "SHOP-2", "DEMO-3": "SHOP-3", "demo-4": "SHOP-4"} {
		equal(t, old, mei.keyNow(old), now)
	}
	equal(t, "comment", mei.want(200, "GET", issuePath+"/DEMO-2/comment", "").at("comments", 0, "id"), comment)
	got := mei.want(200, "GET", issuePath+"/DEMO-2", "")
	equal(t, "same issue", got.at("id"), id)
	equal(t, "sub-tasks", got.texts(got.at("fields", "subtasks"), "key"), "SHOP-3, SHOP-4")
	equal(t, "no epic", got.at("fields", "parent"), nil)
	equal(t, "link", got.at("fields", "issuelinks", 0, "inwardIssue", "key"), "DEMO-5")
	equal(t, "file", mei.want(200, "GET", issuePath+"/SHOP-3", "").at("fields", "attachment", 0, "id"), file)
	log := mei.want(200, "GET", issuePath+"/SHOP-2/changelog", "")
	item := log.at("values", len(log.at("values").([]any))-1, "items", 0).(map[string]any)
	equal(t, "history", fmt.Sprintf("%v %v %v", item["field"], item["fromString"], item["toString"]), "Key DEMO-2 SHOP-2")

	// Whatever takes a key takes the old one too.
	equal(t, "search", mei.found("key = DEMO-2"), "SHOP-2")
	equal(t, "gone", mei.found("project = DEMO"), "DEMO-1, DEMO-5")
	equal(t, "watching", mei.want(201, "POST", bulkPath+"issues/watch", `{"selectedIssueIdsOrKeys":["DEMO-2"]}`).at("taskId") != "", true)
	bulkStep(t, s)
	equal(t, "found by the old key", mei.want(200, "GET", bulkJobs, "").at(0, "done"), float64(1))
	noam.want(404, "GET", issuePath+"/DEMO-2", "")
	ada.want(204, "DELETE", "/rest/gidora/1/project/SHOP/member/"+s.mei, "")
	mei.want(404, "GET", issuePath+"/DEMO-2", "")
	ada.want(200, "PUT", projectPath+"/DEMO", `{"key":"NEWER"}`)
	for _, old := range []string{"DEMO-2", "NEWER-2"} {
		equal(t, old, ada.keyNow(old), "SHOP-2")
	}

	// Nobody else gets the number, and the issue gets it back.
	equal(t, "next", newTask(ada, "NEWER", "Task", ""), "NEWER-6")
	equal(t, "back", ada.carry("NEWER,3", "", "SHOP-2"), "")
	equal(t, "old number", ada.keyNow("SHOP-2"), "NEWER-2")
	equal(t, "its sub-task too", ada.keyNow("SHOP-3"), "NEWER-3")
	equal(t, "again", ada.carry("SHOP,3", "", "NEWER-2"), "")
	equal(t, "the second time", ada.keyNow("NEWER-2"), "SHOP-2")
	ada.want(204, "DELETE", issuePath+"/SHOP-2?deleteSubtasks=true", "")
	ada.want(404, "GET", issuePath+"/NEWER-2", "")
}

func TestMoveEpicWithIssues(t *testing.T) {
	t.Parallel()
	_, ada, _, _ := newFamily(t)
	newShop(ada)
	newTask(ada, "DEMO", "Story", under("DEMO-1"))
	// The epic is named last, and its other story stays.
	task := ada.want(201, "POST", moveIssues, `{"targetToSourcesMapping":{"SHOP,3":{"issueIdsOrKeys":["DEMO-2"]},"SHOP,4":{"issueIdsOrKeys":["DEMO-1"]}}}`).at("taskId").(string)
	equal(t, "moved", ada.finishMove(task), "")
	equal(t, "epic first", ada.keyNow("DEMO-1"), "SHOP-1")
	equal(t, "still in it", ada.want(200, "GET", issuePath+"/DEMO-2", "").at("fields", "parent", "key"), "SHOP-1")
	equal(t, "left behind", ada.want(200, "GET", issuePath+"/DEMO-6", "").at("fields", "parent"), nil)

	// A sub-task on its own needs a parent there, or a type without one.
	newTask(ada, "DEMO", "Sub-task", under("DEMO-5"))
	newTask(ada, "DEMO", "Sub-task", under("DEMO-5"))
	sub := fmt.Sprint(ada.want(200, "GET", issuePath+"/DEMO-7", "").at("fields", "issuetype", "id"))
	equal(t, "alone", ada.carry("SHOP,"+sub, "", "DEMO-7"), "parent")
	equal(t, "under another", ada.carry("SHOP,"+sub+",SHOP-2", "", "DEMO-7"), "")
	equal(t, "its parent", ada.want(200, "GET", issuePath+"/DEMO-7", "").at("fields", "parent", "key"), "SHOP-2")
	equal(t, "as a task", ada.carry("SHOP,1", "", "DEMO-8"), "")
	equal(t, "without one", ada.want(200, "GET", issuePath+"/DEMO-8", "").at("fields", "parent"), nil)
	equal(t, "with sub-tasks", ada.carry("SHOP,4", "", "DEMO-2"), "type")
	ada.want(400, "POST", moveIssues, `{"targetToSourcesMapping":{"SHOP,`+sub+`,DEMO-5":{"issueIdsOrKeys":["DEMO-6"]}}}`)
}

func TestMoveNeedsPermissions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newFamily(t)
	newShop(ada)
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+s.mei+"?role=Viewer", "")
	equal(t, "no creating", mei.carry("SHOP,1", "", "DEMO-5"), "permission")
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+s.mei+"?role=Member", "")
	allow(ada, "2", "BROWSE_PROJECTS", "CREATE_ISSUES", "EDIT_ISSUES", "DELETE_ISSUES")
	equal(t, "no moving", mei.carry("SHOP,1", "", "DEMO-5"), "permission")
	allow(ada, "2", "BROWSE_PROJECTS", "CREATE_ISSUES", "MOVE_ISSUES")
	equal(t, "assignee", mei.want(200, "GET", issuePath+"/DEMO-5", "").at("key"), "DEMO-5")
	ada.want(204, "PUT", issuePath+"/DEMO-5", `{"fields":{"assignee":{"accountId":"`+s.ada+`"}}}`)
	ada.want(200, "PUT", projectPath+"/SHOP", `{"leadAccountId":"`+s.mei+`"}`)
	equal(t, "moving", mei.carry("SHOP,1", "", "DEMO-5"), "")

	// The new project could show Mei what they can't see here.
	_, level := secureDemo(ada, `{"name":"Secret","members":[]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"security":{"id":"`+level+`"}}}`)
	equal(t, "hidden sub-task", mei.carry("SHOP,3", "", "DEMO-2"), "hidden")
	equal(t, "nothing moved", ada.keyNow("DEMO-2"), "DEMO-2")
	equal(t, "a sub-task isn't opened unasked", ada.carry("SHOP,3", "", "DEMO-2"), "security")
	equal(t, "the family stays", ada.keyNow("DEMO-4"), "DEMO-4")
	equal(t, "asked", ada.carry("SHOP,3", `,"targetMandatoryFields":[{"fields":{"security":{"value":["-1"]}}}]`, "DEMO-2"), "")
	equal(t, "open now", ada.want(200, "GET", issuePath+"/DEMO-3", "").at("fields", "security"), nil)
	ada.archive("DEMO-1")
	equal(t, "archived", ada.carry("SHOP,4", "", "DEMO-1"), "archived")
}

func TestMoveKeepsLimitedCommentsPrivate(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	newShop(l.ada)
	l.ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+l.noamID, "")
	l.add(l.mei, `{"type":"role","value":"Quiet"}`)
	equal(t, "a comment that Noam can't see", l.noam.carry("SHOP,1", "", "DEMO-1"), "hidden")
	equal(t, "someone who can", l.ada.carry("SHOP,1", "", "DEMO-1"), "")
	equal(t, "still private", l.noam.want(200, "GET", itsComments, "").at("total"), float64(0))
}

func TestMoveLevels(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	newShop(ada)
	scheme, level := secureDemo(ada, `{"name":"Secret","members":[]}`)
	for range 3 {
		newTask(ada, "DEMO", "Task", `,"security":{"id":"`+level+`"}`)
	}
	equal(t, "never opened unasked", ada.carry("SHOP,1", "", "DEMO-1"), "security")
	open := `,"targetMandatoryFields":[{"fields":{"security":{"value":["-1"]}}}]`
	equal(t, "opened", ada.carry("SHOP,1", open, "DEMO-1"), "")
	equal(t, "open", ada.want(200, "GET", issuePath+"/SHOP-1", "").at("fields", "security"), nil)
	ada.want(204, "PUT", saveSecurity, `{"project":"SHOP","schemeId":`+scheme+`,"previous":0,"version":0}`)
	equal(t, "a level that both have", ada.carry("SHOP,1", open, "DEMO-2"), "")
	equal(t, "kept", ada.want(200, "GET", issuePath+"/SHOP-2", "").at("fields", "security", "id"), level)
}

func TestMoveStatusAndFields(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	shop := newShop(ada)
	p := ada.planner()
	for range 4 {
		newTask(ada, "DEMO", "Task", "")
	}
	flow := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", strings.Replace(projectFlow, "DEMO", "SHOP", 1), `{"workflowId":"`+flow+`"}`)
	for _, key := range []string{"DEMO-1", "DEMO-2", "DEMO-3"} {
		ada.want(204, "POST", issuePath+"/"+key+"/transitions", moveTo("2"))
	}
	status := func(key string) any {
		return ada.want(200, "GET", issuePath+"/"+key, "").at("fields", "status", "id")
	}
	equal(t, "no such status", ada.carry("SHOP,1", "", "DEMO-1"), "status")
	equal(t, "chosen", ada.carry("SHOP,1", `,"targetStatus":[{"statuses":{"3":["2"]}}]`, "DEMO-1"), "")
	equal(t, "done", status("DEMO-1"), "3")
	equal(t, "resolved", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "resolution") != nil, true)
	equal(t, "the first one", ada.carry("SHOP,1", `,"inferStatusDefaults":true`, "DEMO-2"), "")
	equal(t, "to do", status("DEMO-2"), "1")
	for _, bad := range []string{
		`"inferStatusDefaults":true,"targetStatus":[{"statuses":{"3":["2"]}}]`,
		`"targetStatus":[{"statuses":{"3":["2"],"1":["2"]}}]`,
		`"inferFieldDefaults":true,"targetMandatoryFields":[{"fields":{"labels":{"value":["a"]}}}]`,
		`"targetMandatoryFields":[{"fields":{"labels":{"value":"a"}}}]`,
		`"targetMandatoryFields":[{"fields":{"issuetype":{"value":["1"]}}}]`,
		`"targetClassification":[{"classifications":{}}]`,
	} {
		ada.want(400, "POST", moveIssues, `{"targetToSourcesMapping":{"SHOP,1":{"issueIdsOrKeys":["DEMO-3"],`+bad+`}}}`)
	}
	for _, place := range []string{"SHOP", "SHOP,99", "NONE,1", "SHOP,1,NONE-1", "SHOP,1,,"} {
		ada.want(400, "POST", moveIssues, `{"targetToSourcesMapping":{"`+place+`":{"issueIdsOrKeys":["DEMO-3"]}}}`)
	}
	ada.want(400, "POST", moveIssues, `{"targetToSourcesMapping":{}}`)

	// Parts with the same name are kept. What belongs to the old project is not.
	newComponent(ada, "DEMO", "Web", "")
	newComponent(ada, "DEMO", "Old", "")
	newComponent(ada, "SHOP", "web", "")
	newVersion(ada, "DEMO", "1.0", "")
	newVersion(ada, "SHOP", "1.0", "")
	field := addField(ada, "select")
	addContext(ada, field, "Demo", projectID(ada, "DEMO"))
	_, red, green := addContext(ada, field, "Shop", shop)
	key := newTask(ada, "DEMO", "Task", having("components", "Web", "Old")+having("fixVersions", "1.0")+`,"`+field+`":{"value":"Red"}`)
	sprint := p.create("Week")
	p.start(sprint)
	p.add(sprint, key)
	equal(t, "with parts", ada.carry("SHOP,1", "", key), "")
	equal(t, "components", parts(ada, key), "web")
	got := ada.want(200, "GET", issuePath+"/"+key, "")
	equal(t, "version", got.texts(got.at("fields", "fixVersions"), "name"), "1.0")
	equal(t, "choice", got.at("fields", field, "id"), red)
	equal(t, "no sprint", mei.found("sprint = "+sprint), "")

	// A required field asks for a value, and only fills what is empty.
	form := ada.want(200, "GET", "/rest/gidora/1/screens", "")
	ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"action":"update","version":%v,"id":"1","fields":[
 {"key":"labels","create":true,"edit":true,"page":true,"required":true},
 {"key":%q,"create":true,"edit":true,"page":true,"required":true}]}`, form.at("version"), field))
	equal(t, "missing", ada.carry("SHOP,1", "", "DEMO-4"), "required")
	ada.want(204, "PUT", issuePath+"/DEMO-4", `{"fields":{"labels":["own"]}}`)
	fill := `,"targetMandatoryFields":[{"fields":{"labels":{"value":["new"]},"` + field + `":{"value":["` + green + `"]}}}]`
	equal(t, "filled", ada.carry("SHOP,1", fill, "DEMO-4"), "")
	got = ada.want(200, "GET", issuePath+"/DEMO-4", "")
	equal(t, "own label", fmt.Sprint(got.at("fields", "labels")), "[own]")
	equal(t, "choice", got.at("fields", field, "value"), "Green")
	equal(t, "replaced", ada.carry("SHOP,2", strings.Replace(fill, `["new"]`, `["new"],"retain":false`, 1), "SHOP-1"), "")
	equal(t, "same project, other type", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "issuetype", "id"), "2")
	equal(t, "same key", ada.keyNow("DEMO-1"), "SHOP-1")
}

func TestMoveTellsWatchers(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	newShop(ada)
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+s.mei, "")
	// Nobody hears of edits unless the scheme of the new project says so.
	scheme := ada.want(201, "POST", noticePath, noticeBody("Ours", tells(2, "CurrentAssignee", ""))).at("id").(string)
	ada.want(200, "PUT", projectPath+"/SHOP", `{"notificationScheme":`+scheme+`}`)
	for range 2 {
		newTask(mei, "DEMO", "Task", `,"assignee":{"accountId":"`+s.mei+`"}`)
	}
	equal(t, "moved", ada.carry("SHOP,1", "", "DEMO-1", "DEMO-2"), "")
	unread(mei, 1)
	equal(t, "assignee stays", mei.want(200, "GET", issuePath+"/SHOP-1", "").at("fields", "assignee", "accountId"), s.mei)
	ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	equal(t, "back", ada.carry("DEMO,1", "", "SHOP-1"), "")
	equal(t, "not theirs any more", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "assignee"), nil)
}

func TestMoveIsNoWayAroundEditing(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newFamily(t)
	newShop(ada)
	ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+s.mei, "")
	replace := `,"targetMandatoryFields":[{"fields":{"summary":{"value":["Replaced"],"retain":false}}}]`

	// Nobody can see that these sub-tasks are in the way, but they are.
	_, level := secureDemo(ada, `{"name":"Secret","members":[]}`)
	for _, key := range []string{"DEMO-3", "DEMO-4"} {
		ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"security":{"id":"`+level+`"}}}`)
	}
	equal(t, "hidden sub-tasks", mei.carry("DEMO,4", "", "DEMO-2"), "hidden")
	equal(t, "same level", mei.carry("DEMO,1", "", "DEMO-2"), "")

	allow(ada, "2", "BROWSE_PROJECTS", "CREATE_ISSUES", "MOVE_ISSUES")
	equal(t, "another type", mei.carry("DEMO,3", "", "DEMO-5"), "permission")
	equal(t, "another summary", mei.carry("DEMO,1", replace, "DEMO-5"), "permission")
	equal(t, "elsewhere", mei.carry("SHOP,1", replace, "DEMO-5"), "permission")
	equal(t, "only moving", mei.carry("SHOP,1", "", "DEMO-5"), "")
	equal(t, "its summary", mei.want(200, "GET", issuePath+"/DEMO-5", "").at("fields", "summary") != "Replaced", true)
}

func TestMoveFillsWhatIsLost(t *testing.T) {
	t.Parallel()
	s, ada, _, _ := newFamily(t)
	shop := newShop(ada)
	field := addField(ada, "select")
	context, _, _ := addContext(ada, field, "Demo", projectID(ada, "DEMO"))
	shopContext, _, _ := addContext(ada, field, "Shop", shop)
	ada.want(200, "POST", fieldPath+"/"+field+"/context/"+context+"/option", `{"options":[{"value":"Blue"}]}`)
	key := newTask(ada, "DEMO", "Task", `,"`+field+`":{"value":"Blue"}`)
	choice := func() any { return ada.want(200, "GET", issuePath+"/"+key, "").at("fields", field) }
	equal(t, "before", choice() != nil, true)
	equal(t, "there", ada.carry("SHOP,1", "", key), "")
	equal(t, "a choice that Shop doesn't have", choice(), nil)
	equal(t, "back", ada.carry("DEMO,1", "", key), "")
	equal(t, "the choice again", choice().(map[string]any)["value"], "Blue")

	// Another choice there doesn't replace the one here, and of several none is lost.
	ada.want(200, "POST", fieldPath+"/"+field+"/context/"+shopContext+"/option", `{"options":[{"value":"Purple"}]}`)
	equal(t, "there again", ada.carry("SHOP,1", "", key), "")
	ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"`+field+`":{"value":"Purple"}}}`)
	equal(t, "back with another", ada.carry("DEMO,1", "", key), "")
	equal(t, "the first choice", choice().(map[string]any)["value"], "Blue")
	many := addField(ada, "multiselect")
	manyContext, _, _ := addContext(ada, many, "Demo", projectID(ada, "DEMO"))
	addContext(ada, many, "Shop", shop)
	ada.want(200, "POST", fieldPath+"/"+many+"/context/"+manyContext+"/option", `{"options":[{"value":"Blue"}]}`)
	ada.want(204, "PUT", issuePath+"/"+key, `{"fields":{"`+many+`":[{"value":"Red"},{"value":"Blue"}]}}`)
	several := func() string {
		got := ada.want(200, "GET", issuePath+"/"+key, "")
		return got.texts(got.at("fields", many), "value")
	}
	equal(t, "several there", ada.carry("SHOP,1", "", key), "")
	equal(t, "what Shop has", several(), "Red")
	equal(t, "several back", ada.carry("DEMO,1", "", key), "")
	equal(t, "all of them", several(), "Red, Blue")

	// Someone who can't be assigned there makes room for whoever can.
	ada.want(204, "PUT", issuePath+"/DEMO-5", `{"fields":{"assignee":{"accountId":"`+s.mei+`"}}}`)
	form := ada.want(200, "GET", "/rest/gidora/1/screens", "")
	ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"action":"update","version":%v,"id":"1","fields":[
 {"key":"assignee","create":true,"edit":true,"page":true,"required":true},
 {"key":"timetracking","create":true,"edit":true,"page":true,"required":true}]}`, form.at("version")))
	fill := func(estimate string) string {
		return `,"targetMandatoryFields":[{"fields":{"assignee":{"value":["` + s.ada + `"]},"timetracking":{"value":["` + estimate + `"]}}}]`
	}
	equal(t, "nothing given", ada.carry("SHOP,1", "", "DEMO-5"), "required")
	equal(t, "no duration", ada.carry("SHOP,1", fill("soon"), "DEMO-5") != "", true)
	ada.want(200, "PUT", projectPath+"/SHOP", `{"leadAccountId":"`+s.ada+`"}`)
	equal(t, "given", ada.carry("SHOP,1", fill("2h"), "DEMO-5"), "")
	got := ada.want(200, "GET", issuePath+"/DEMO-5", "")
	equal(t, "assignee", got.at("fields", "assignee", "accountId"), s.ada)
	equal(t, "estimate", got.at("fields", "timetracking", "originalEstimate"), "2h")
	equal(t, "not on the form", ada.carry("SHOP,1", `,"targetMandatoryFields":[{"fields":{"labels":{"value":["a"]}}}]`, key) != "", true)
}

func TestPickerKnowsFormerKeys(t *testing.T) {
	t.Parallel()
	_, ada, _, _ := newFamily(t)
	newShop(ada)
	equal(t, "moved", ada.carry("SHOP,3", "", "DEMO-2"), "")
	offered := func(more string) string {
		got := ada.want(200, "GET", "/rest/api/3/issue/picker?query=SHOP&currentJQL=project%3DSHOP&currentIssueKey=DEMO-3"+more, "")
		var keys []string
		for _, section := range got.at("sections").([]any) {
			for _, i := range section.(map[string]any)["issues"].([]any) {
				keys = append(keys, i.(map[string]any)["key"].(string))
			}
		}
		return strings.Join(keys, " ")
	}
	equal(t, "without itself", strings.Contains(offered(""), "SHOP-2"), false)
	equal(t, "with its parent", strings.Contains(offered(""), "SHOP-1"), true)
	equal(t, "without its parent", strings.Contains(offered("&showSubTaskParent=false"), "SHOP-1"), false)
}
