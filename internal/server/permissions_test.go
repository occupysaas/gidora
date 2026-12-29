package server

import (
	"fmt"
	"testing"
)

const minePath = "/rest/api/3/mypermissions"
const permissionsPath = "/rest/api/3/permissions"

func TestNamedPermissions(t *testing.T) {
	for _, role := range []string{"Viewer", "Member", "Administrator", "lead", "server", "outside"} {
		t.Run(role, func(t *testing.T) {
			s, ada, mei, _, noam := newIssueSite(t)
			const members = "/rest/gidora/1/project/DEMO/member/"
			const project = "/rest/api/3/project/DEMO"
			const one = issuePath + "/DEMO-1"
			ada.want(201, "POST", issuePath, newIssueBody("One"))
			ada.want(201, "POST", issuePath, newIssueBody("Two"))
			who, other, id := mei, ada, s.mei
			if role == "server" {
				who, other, id = ada, mei, s.ada
			}
			own := one + "/comment/" + addComment(who, "DEMO-1", "Mine")
			theirs := one + "/comment/" + addComment(other, "DEMO-1", "Theirs")
			attach := func(c *client) string {
				return filePath + c.want(200, "POST", filesPath, form("a.txt", "text/plain", "a")).at(0, "id").(string)
			}
			const work = `{"timeSpent":"10m"}`
			addWork := func(c *client) string { return logsPath + "/" + c.want(201, "POST", logsPath, work).at("id").(string) }
			ownWork, otherWork := addWork(who), addWork(other)
			ownFile, theirFile := attach(who), attach(other)
			target := ada.want(200, "GET", one+"/transitions", "").at("transitions", 0, "id").(string)
			switch role {
			case "outside":
				ada.want(204, "DELETE", members+id, "")
			case "lead", "server":
				ada.want(200, "PUT", project, `{"leadAccountId":"`+s.mei+`"}`)
				if role == "server" {
					ada.want(204, "DELETE", members+id, "")
				}
			default:
				ada.want(204, "PUT", members+id+"?role="+role, "")
			}
			visible, server := role != "outside", role == "server"
			manage := role == "Administrator" || role == "lead" || server
			write := manage || role == "Member"
			catalogue := who.want(200, "GET", permissionsPath, "")
			anywhere := who.want(200, "GET", minePath, "")
			mine := anywhere
			if visible {
				mine = who.want(200, "GET", minePath+"?issueKey=DEMO-1", "")
			} else {
				who.want(404, "GET", minePath+"?issueKey=DEMO-1", "")
			}
			board := fmt.Sprint(ada.want(200, "GET", boardPath, "").at("values", 0, "id"))
			for action, allowed := range map[string]bool{"create": write, "edit": manage, "browse": visible} {
				results := who.want(200, "GET", "/rest/api/3/project/search?action="+action, "")
				equal(t, action, len(results.at("values").([]any)) == 1, allowed)
			}
			shop := newShop(ada)
			ada.want(204, "PUT", "/rest/gidora/1/project/SHOP/member/"+id, "")
			ops := []struct {
				key                string
				grant              bool
				method, path, body string
				success            int
			}{
				{"BROWSE_PROJECTS", visible, "GET", one, "", 200},
				{"CREATE_ISSUES", write, "POST", issuePath, newIssueBody("New"), 201},
				{"EDIT_ISSUES", write, "PUT", one, `{"fields":{"summary":"Edited"}}`, 204},
				{"LINK_ISSUES", write, "POST", linkPath, linkBody("Blocks", "DEMO-1", "DEMO-2"), 201},
				{"ASSIGN_ISSUES", write, "PUT", one + "/assignee", `{"accountId":null}`, 204},
				{"ASSIGNABLE_USER", write && !server, "PUT", one + "/assignee", `{"accountId":"` + id + `"}`, 204},
				{"MODIFY_REPORTER", server, "PUT", one, `{"fields":{"summary":"Mixed","reporter":{"accountId":"` + noam + `"}},"update":{"assignee":[{"set":null}]}}`, 204},
				{"TRANSITION_ISSUES", write, "POST", one + "/transitions", `{"transition":{"id":"` + target + `"}}`, 204},
				{"SCHEDULE_ISSUES", write, "PUT", "/rest/agile/1.0/issue/rank", `{"issues":["DEMO-1"],"rankAfterIssue":"DEMO-2"}`, 204},
				{"MANAGE_SPRINTS_PERMISSION", write, "POST", sprintPath, `{"name":"Week 1","originBoardId":` + board + `}`, 201},
				{"WORK_ON_ISSUES", write, "POST", logsPath, work, 201},
				{"EDIT_OWN_WORKLOGS", write, "PUT", ownWork, work, 200},
				{"EDIT_ALL_WORKLOGS", manage, "PUT", otherWork, work, 200},
				{"DELETE_OWN_WORKLOGS", write, "DELETE", ownWork, "", 204},
				{"DELETE_ALL_WORKLOGS", manage, "DELETE", otherWork, "", 204},
				{"ADD_COMMENTS", write, "POST", one + "/comment", commentBody("Hello"), 201},
				{"EDIT_OWN_COMMENTS", write, "PUT", own, commentBody("Edited"), 200},
				{"DELETE_OWN_COMMENTS", write, "DELETE", own, "", 204},
				{"DELETE_ALL_COMMENTS", manage, "DELETE", theirs, "", 204},
				{"CREATE_ATTACHMENTS", write, "POST", filesPath, form("b.txt", "text/plain", "b"), 200},
				{"DELETE_OWN_ATTACHMENTS", write, "DELETE", ownFile, "", 204},
				{"DELETE_ALL_ATTACHMENTS", manage, "DELETE", theirFile, "", 204},
				{"SET_ISSUE_SECURITY", manage, "PUT", one, `{"fields":{"security":null}}`, 204},
				{"MANAGE_WATCHERS", manage, "POST", one + "/watchers", `"` + s.ada + `"`, 204},
				{"ADMINISTER_PROJECTS", manage, "PUT", project, `{"name":"Changed"}`, 200},
				{"MOVE_ISSUES", write, "POST", moveIssues, `{"targetToSourcesMapping":{"` + shop + `,1":{"issueIdsOrKeys":["DEMO-2"]}}}`, 201},
				{"DELETE_ISSUES", write, "DELETE", one, "", 204},
				{"ADMINISTER", server, "GET", peoplePath, "", 200},
				{"USER_PICKER", true, "GET", "/rest/api/3/user/search?query=Mei", "", 200},
				{"CREATE_PROJECT", server, "POST", "/rest/api/3/project", `{"key":"NEXT","name":"Next"}`, 201},
			}
			equal(t, "catalogue size", len(catalogue.at("permissions").(map[string]any)), len(ops))
			if visible {
				who.want(403, "PUT", theirs, commentBody("Changed"))
			}
			for _, op := range ops {
				equal(t, op.key, catalogue.at("permissions", op.key, "key"), op.key)
				equal(t, op.key, anywhere.at("permissions", op.key, "havePermission"), op.grant)
				equal(t, op.key, mine.at("permissions", op.key, "havePermission"), op.grant)
				actor, want := who, op.success
				if op.key == "ASSIGNABLE_USER" {
					actor = ada
				}
				// Each issue that a job to move finds is refused by itself.
				if !op.grant && op.key != "MOVE_ISSUES" {
					want = 403
					switch {
					case op.key == "ASSIGNABLE_USER" || op.key == "MODIFY_REPORTER" && write:
						want = 400
					case op.key == "LINK_ISSUES":
						want = 404
					case !visible && op.key != "ADMINISTER" && op.key != "CREATE_PROJECT":
						want = 404
					}
				}
				result := actor.want(want, op.method, op.path, op.body)
				if op.key == "MOVE_ISSUES" {
					equal(t, "refused to move", who.finishMove(result.at("taskId").(string)) != "", !op.grant)
				}
				if op.key == "MODIFY_REPORTER" && want == 400 {
					equal(t, "reporter error", result.at("errors", "reporter"), "Only an administrator can choose the reporter.")
					got := who.want(200, "GET", one, "")
					equal(t, "unchanged", got.at("fields", "summary"), "Edited")
					equal(t, "still assigned", got.at("fields", "assignee", "accountId"), id)
				}
			}
		})
	}
}

func TestPermissionContexts(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const check = permissionsPath + "/check"
	s.anonymous().want(401, "GET", permissionsPath, "")
	s.anonymous().want(401, "GET", minePath, "")
	s.anonymous().want(401, "POST", check, "{}")
	issue := mei.want(201, "POST", issuePath, newIssueBody("One")).at("id").(string)
	project := ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"NEW"}`).at("id").(string)
	for _, q := range []string{"projectKey=demo", "projectId=" + project, "issueKey=DEMO-1", "issueId=" + issue, "issueKey=NEW-1"} {
		got := mei.want(200, "GET", minePath+"?permissions=EDIT_ISSUES,ADMINISTER&"+q, "")
		equal(t, q, len(got.at("permissions").(map[string]any)), 2)
		equal(t, q, got.at("permissions", "EDIT_ISSUES", "havePermission"), true)
		equal(t, q, got.at("permissions", "ADMINISTER", "havePermission"), false)
		noam.want(404, "GET", minePath+"?"+q, "")
	}
	for _, q := range []string{"permissions=UNKNOWN", "issueId=1&projectKey=NEW", "projectKey=", "commentId=1", "permissions="} {
		mei.want(400, "GET", minePath+"?"+q, "")
	}
	hidden := ada.want(201, "POST", "/rest/api/3/project", `{"key":"HIDE","name":"Private"}`).at("id")
	body := fmt.Sprintf(`{"globalPermissions":["ADMINISTER","USER_PICKER"],"projectPermissions":[{"permissions":["EDIT_ISSUES","ADMINISTER_PROJECTS"],"projects":[%s,%s,%v,999999],"issues":[%s,999999]}]}`, project, project, hidden, issue)
	for _, got := range []reply{mei.want(200, "POST", check, body), ada.want(200, "POST", check, `{"accountId":"`+s.mei+`",`+body[1:])} {
		equal(t, "global", fmt.Sprint(got.at("globalPermissions")), "[USER_PICKER]")
		equal(t, "grants", len(got.at("projectPermissions").([]any)), 1)
		equal(t, "grant", got.at("projectPermissions", 0, "permission"), "EDIT_ISSUES")
		equal(t, "visible projects", fmt.Sprint(got.at("projectPermissions", 0, "projects")), "["+project+"]")
		equal(t, "visible issues", fmt.Sprint(got.at("projectPermissions", 0, "issues")), "["+issue+"]")
	}
	empty := noam.want(200, "POST", check, body)
	equal(t, "hidden grants", len(empty.at("projectPermissions").([]any)), 0)
	global := mei.want(200, "POST", check, `{"globalPermissions":["USER_PICKER","USER_PICKER"]}`)
	equal(t, "single grant", fmt.Sprint(global.at("globalPermissions")), "[USER_PICKER]")
	noam.want(403, "POST", check, `{"accountId":"`+s.mei+`",`+body[1:])
	for _, bad := range []string{`{}`, `{"globalPermissions":["EDIT_ISSUES"]}`, `{"projectPermissions":[{"permissions":["EDIT_ISSUES"]}]}`, `{"projectPermissions":[{"projects":[1],"permissions":["UNKNOWN"]}]}`} {
		mei.want(400, "POST", check, bad)
	}
}
