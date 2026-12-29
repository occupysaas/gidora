package server

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

const ownProgram = `{"name":"Build server","description":"","redirects":[],"scopes":["read:jira-work","write:jira-work","read:jira-user"],"active":true,"confidential":true,"ownAccount":true}`

// ownToken asks for access to the program's own account.
func (s *site) ownToken(status int, id, secret string, extra ...string) reply {
	form := url.Values{"grant_type": {"client_credentials"}}
	if len(extra) > 0 {
		form.Set("scope", extra[0])
	}
	c := s.withToken(id, secret)
	c.header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.want(status, "POST", "/oauth/token", form.Encode())
}

func (s *site) asProgram(token reply) *client {
	c := s.anonymous()
	c.header.Set("Authorization", "Bearer "+token.at("access_token").(string))
	return c
}

func TestProgramAccount(t *testing.T) {
	s, ada, _, noam, _ := newIssueSite(t)
	for old, bad := range map[string]string{
		`"confidential":true`: `"confidential":false`,
		`"name":"Build`:       `"name":"","x":"`,
	} {
		ada.want(400, "POST", appPrograms, strings.Replace(ownProgram, old, bad, 1))
	}
	ada.want(400, "POST", appPrograms, strings.Replace(ownProgram, `"ownAccount":true`, `"ownAccount":false`, 1)) // needs addresses
	made := ada.want(201, "POST", appPrograms, ownProgram)
	id, secret, account := made.at("id").(string), made.at("secret").(string), made.at("accountId").(string)

	s.ownToken(401, id, "wrong")
	s.ownToken(400, id, secret, "manage:jira-project")
	s.ownToken(400, id, secret, "offline_access")
	token := s.ownToken(200, id, secret)
	if _, ok := token.body.(map[string]any)["refresh_token"]; ok {
		t.Error("the program got a refresh token")
	}
	program := s.asProgram(token)
	me := program.want(200, "GET", "/rest/api/3/myself", "")
	equal(t, "account", fmt.Sprint(me.at("accountId"), me.at("accountType"), me.at("displayName")), account+"appBuild server")
	if _, ok := me.body.(map[string]any)["emailAddress"]; ok {
		t.Error("the program has an email address")
	}

	// It has the rights that it was given, as a person has.
	ada.want(201, "POST", issuePath, newIssueBody("First"))
	program.want(404, "GET", issuePath+"/DEMO-1", "")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+account, "")
	program.want(200, "GET", issuePath+"/DEMO-1", "")
	key := program.want(201, "POST", issuePath, newIssueBody("From the build")).at("key").(string)
	issue := ada.want(200, "GET", issuePath+"/"+key, "")
	equal(t, "reporter", issue.at("fields", "reporter", "displayName"), any("Build server"))
	program.want(403, "GET", "/rest/gidora/1/tokens", "")
	readOnly := s.asProgram(s.ownToken(200, id, secret, "read:jira-work"))
	readOnly.want(200, "GET", issuePath+"/"+key, "")
	readOnly.want(403, "POST", issuePath, newIssueBody("No"))

	// It can be the assignee, but isn't offered for mentions and gets no messages.
	ada.want(204, "PUT", issuePath+"/"+key+"/assignee", fmt.Sprintf(`{"accountId":%q}`, account))
	ada.want(201, "POST", issuePath+"/"+key+"/comment", `{"body":`+`{"type":"doc","version":1,"content":[`+mentionOf("Look", account, "Build server")+`]}`+`}`)
	var messages int
	if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM notifications WHERE recipient=$1", account).Scan(&messages); err != nil {
		t.Fatal(err)
	}
	equal(t, "messages", messages, 0)
	equal(t, "mentions", len(ada.want(200, "GET", "/rest/api/3/user/viewissue/search?query=build&issueKey="+key, "").body.([]any)), 0)
	equal(t, "assignees", len(ada.want(200, "GET", "/rest/api/3/user/assignable/search?query=build&issueKey="+key, "").body.([]any)), 1)

	// Nobody signs in with it or makes it an administrator.
	people := "/rest/gidora/1/people/" + account
	ada.want(400, "PUT", people, `{"administrator":true}`)
	ada.want(400, "PUT", people, `{"active":false}`)
	ada.want(404, "POST", people+"/link", "")
	s.anonymous().want(401, "POST", "/rest/gidora/1/session", `{"email":"","password":""}`)
	noam.want(403, "GET", appPrograms, "")

	// Withdrawing a token ends only that one.
	c := s.withToken(id, secret)
	c.header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.want(200, "POST", "/oauth/revoke", url.Values{"token": {token.at("access_token").(string)}}.Encode())
	program.want(401, "GET", "/rest/api/3/myself", "")
	readOnly.want(200, "GET", issuePath+"/"+key, "")
}

func TestProgramAccountChanges(t *testing.T) {
	s, ada, _, _, _ := newIssueSite(t)
	// A program can get an account later.
	plain := strings.NewReplacer(`,"ownAccount":true`, "", `"redirects":[]`, `"redirects":["https://build.example.org/back"]`).Replace(ownProgram)
	made := ada.want(201, "POST", appPrograms, plain)
	id, secret := made.at("id").(string), made.at("secret").(string)
	equal(t, "refusal", s.ownToken(400, id, secret).at("error"), any("unauthorized_client"))
	path := appPrograms + "/" + id
	account := ada.want(200, "PUT", path, ownProgram).at("accountId").(string)
	ada.want(400, "PUT", path, strings.Replace(ownProgram, `"ownAccount":true`, `"ownAccount":false`, 1))

	// A new name keeps its access. Fewer permissions end what goes beyond them.
	wide, narrow := s.asProgram(s.ownToken(200, id, secret)), s.asProgram(s.ownToken(200, id, secret, "read:jira-user"))
	renamed := strings.Replace(ownProgram, "Build server", "Builder", 1)
	equal(t, "account", ada.want(200, "PUT", path, renamed).at("accountId"), any(account))
	equal(t, "name", wide.want(200, "GET", "/rest/api/3/myself", "").at("displayName"), any("Builder"))
	ada.want(200, "PUT", path, strings.Replace(renamed, `,"write:jira-work"`, "", 1))
	wide.want(401, "GET", "/rest/api/3/myself", "")
	narrow.want(200, "GET", "/rest/api/3/myself", "")

	// Both secrets work for a while, or only the new one.
	second := ada.want(200, "POST", path+"/secret?keepOld=true", "")
	if second.at("oldSecretUntil") == nil {
		t.Error("the end of the old secret isn't told")
	}
	s.ownToken(200, id, secret)
	s.ownToken(200, id, second.at("secret").(string))
	if _, err := s.db.Exec(t.Context(), "UPDATE oauth_apps SET previous_until=now()"); err != nil {
		t.Fatal(err)
	}
	s.ownToken(401, id, secret)
	third := ada.want(200, "POST", path+"/secret?keepOld=true", "").at("secret").(string)
	s.ownToken(401, id, secret)
	fourth := ada.want(200, "POST", path+"/secret", "").at("secret").(string)
	s.ownToken(401, id, third)
	s.ownToken(200, id, fourth)

	// Turning it off and on.
	ada.want(200, "PUT", path, strings.Replace(ownProgram, `"active":true`, `"active":false`, 1))
	narrow.want(401, "GET", "/rest/api/3/myself", "")
	s.ownToken(401, id, fourth)
	user := "/rest/api/3/user?accountId=" + account
	equal(t, "active", ada.want(200, "GET", user, "").at("active"), any(false))
	ada.want(200, "PUT", path, ownProgram)
	last := s.asProgram(s.ownToken(200, id, fourth))
	last.want(200, "GET", "/rest/api/3/myself", "")

	// Its account outlives it, for the issues that name it.
	ada.want(204, "DELETE", path, "")
	last.want(401, "GET", "/rest/api/3/myself", "")
	gone := ada.want(200, "GET", user, "")
	equal(t, "afterwards", fmt.Sprint(gone.at("displayName"), gone.at("active"), gone.at("accountType")), "Build serverfalseapp")
}

func TestProgramAccountWebhooks(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	body := strings.NewReplacer(`"redirects":[]`, `"redirects":["https://build.example.org/back"]`, `"write:jira-work"`, `"manage:jira-webhook"`).Replace(ownProgram)
	made := h.ada.want(201, "POST", appPrograms, body)
	program := h.asProgram(h.ownToken(200, made.at("id").(string), made.at("secret").(string)))
	program.want(200, "POST", appHooks, registration(hookTarget, createdHook))
	hooks := func() int {
		return len(h.asProgram(h.ownToken(200, made.at("id").(string), made.at("secret").(string))).want(200, "GET", appHooks, "").at("values").([]any))
	}
	equal(t, "webhooks", hooks(), 1)
	h.ada.want(200, "PUT", appPrograms+"/"+made.at("id").(string), strings.Replace(body, "Build server", "Builder", 1))
	equal(t, "webhooks after a new name", hooks(), 1)
	// Losing the permission ends them for good.
	id := made.at("id").(string)
	h.ada.want(200, "PUT", appPrograms+"/"+id, strings.Replace(body, `"manage:jira-webhook"`, `"write:jira-work"`, 1))
	h.ada.want(200, "PUT", appPrograms+"/"+id, body)
	equal(t, "webhooks after losing the permission", hooks(), 0)
}

// A build server needs no person: its account sees the issue, and that is enough.
func TestProgramAccountDevelopment(t *testing.T) {
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Built"))
	made := ada.want(201, "POST", appPrograms, strings.Replace(ownProgram, "write:jira-work", "send:gidora-development", 1))
	program := s.asProgram(s.ownToken(200, made.at("id").(string), made.at("secret").(string)))
	log := ada.want(201, "POST", issuePath+"/DEMO-1/worklog", `{"timeSpent":"10m"}`)
	equal(t, "a person's work", log.at("author", "accountType"), any("atlassian"))
	builds := func() int { return len(ada.want(200, "GET", development, "").at("builds").([]any)) }
	program.want(202, "POST", buildPath+"bulk", buildData)
	equal(t, "builds before it is a member", builds(), 0)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+made.at("accountId").(string), "")
	program.want(202, "DELETE", buildPath+"pipelines/main/builds/2", "")
	program.want(202, "POST", buildPath+"bulk", buildData)
	equal(t, "builds", builds(), 1)
}
