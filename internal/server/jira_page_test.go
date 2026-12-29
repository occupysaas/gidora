package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
)

const jiraPath = "/rest/gidora/1/jira-import"

func TestJiraRights(t *testing.T) {
	s := newSite(t)
	ada := s.signIn("ada@example.com")
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Build"}`).at("token").(string)
	mei := s.signIn("mei@example.com")
	for _, method := range []string{"GET", "POST"} {
		s.anonymous().want(401, method, jiraPath, "")
		mei.want(403, method, jiraPath, "")
		s.withToken("ada@example.com", token).want(403, method, jiraPath, "")
	}
	ada.header.Set("Sec-Fetch-Site", "cross-site")
	ada.want(403, "POST", jiraPath, "{}")
	ada.header.Del("Sec-Fetch-Site")
	for _, host := range []string{"http://example.atlassian.net", "https://a.b.atlassian.net", "https://atlassian.net", "https://127.0.0.1", "https://a.atlassian.net:443", "https://a.atlassian.net/", "https://u@a.atlassian.net", "https://a.atlassian.net.evil", "https://-a.atlassian.net"} {
		ada.want(400, "POST", jiraPath, fmt.Sprintf(`{"action":"list","site":%q,"email":"ada@example.com","token":%q}`, host, rand.Text()))
	}
	if _, err := s.db.Exec(t.Context(), "UPDATE users SET active=false WHERE account_id=$1", s.ada); err != nil {
		t.Fatal(err)
	}
	ada.want(401, "GET", jiraPath, "")
}

type pageTransport func(*http.Request) (*http.Response, error)

func (f pageTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestJiraPage(t *testing.T) {
	s := newSite(t)
	secret := rand.Text()
	remote := &jiratest.Site{Failures: []string{"401"}}
	blocked := make(chan struct{}, 2)
	waitForPage := func() {
		select {
		case <-blocked:
		case <-time.After(30 * time.Second):
			t.Fatal("import never requested its second page")
		}
	}
	serve := func(pause bool) (*client, *jira.Runner) {
		runner := &jira.Runner{Transport: pageTransport(func(r *http.Request) (*http.Response, error) {
			_, value, _ := r.BasicAuth()
			if value != secret {
				t.Error("wrong Jira token")
			}
			if pause && r.URL.Query().Get("nextPageToken") != "" && strings.HasSuffix(r.URL.Path, "/search/jql") {
				blocked <- struct{}{}
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			rec := httptest.NewRecorder()
			remote.ServeHTTP(rec, r)
			return rec.Result(), nil
		})}
		h, err := New(Config{DB: s.db, Jira: runner, FileLimit: fileLimit})
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		t.Cleanup(func() {
			if err := runner.Shutdown(context.Background()); err != nil {
				t.Error(err)
			}
		})
		copy := *s
		copy.url = srv.URL
		return copy.signIn("ada@example.com"), runner
	}
	a, _ := serve(false)
	b, owner := serve(true)
	check := func(r reply) reply {
		data, err := json.Marshal(r.body)
		if err != nil || strings.Contains(string(data), secret) {
			t.Fatal("unsafe reply")
		}
		return r
	}
	post := func(c *client, status int, action, id string, more string) reply {
		return check(c.want(status, "POST", jiraPath, fmt.Sprintf(`{"action":%q,"id":%q,"token":%q%s}`, action, id, secret, more)))
	}
	wait := func(c *client, step string) reply {
		deadline := time.Now().Add(30 * time.Second)
		for {
			r := check(c.want(200, "GET", jiraPath, ""))
			if r.at("step") == step {
				return r
			}
			if r.at("step") == "failed" || time.Now().After(deadline) {
				t.Fatalf("waiting for %s, got %v", step, r.body)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	const login = `,"site":"https://example.atlassian.net","email":"ada@example.com"`
	equal(t, "credentials", post(a, 502, "list", "", login).at("errorMessages", 0), "credentials")
	list := post(a, 200, "list", "", login)
	equal(t, "second project", list.at("projects", 1, "key"), "DEMO")
	post(a, 400, "check", "", login+`,"keys":["SHOP","SHOP"]`)
	post(a, 200, "check", "", login+`,"keys":["SHOP"]`)
	checked := wait(b, "checked")
	id := checked.at("id").(string)
	equal(t, "estimate", checked.at("projects", 0, "estimate"), float64(1))
	noJiraSecret(t, s, secret)
	post(a, 409, "start", "stale", "")
	const addresses = `,"addresses":{"mei":"MEI@example.com"}`
	post(a, 400, "match", id, `,"addresses":{"mei":"invalid"}`)
	preview := post(a, 200, "match", id, addresses)
	equal(t, "match", preview.at("people", 0, "match"), "Mei Tanaka")
	run := post(b, 200, "start", id, addresses)
	waitForPage()
	post(a, 409, "start", id, addresses)
	post(a, 409, "discard", run.at("id").(string), "")
	running := wait(a, "importing")
	equal(t, "counted by the check", running.at("projects", 0, "estimate"), float64(2))
	equal(t, "committed", running.at("projects", 0, "issues"), float64(1))
	equal(t, "none is complete yet", running.at("projects", 0, "complete"), float64(0))
	noJiraSecret(t, s, secret)
	post(a, 200, "stop", run.at("id").(string), "")
	paused := wait(a, "paused")
	post(b, 200, "resume", paused.at("id").(string), "")
	waitForPage()
	if err := owner.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	wait(a, "paused")
	// A killed worker never got to save the last step.
	if _, err := s.db.Exec(t.Context(), "UPDATE jira_run SET step='importing',stop=false"); err != nil {
		t.Fatal(err)
	}
	restarted, _ := serve(false)
	paused = wait(restarted, "paused")
	post(restarted, 200, "resume", paused.at("id").(string), "")
	done := wait(a, "done")
	equal(t, "issues", done.at("projects", 0, "issues"), float64(2))
	equal(t, "complete", done.at("projects", 0, "complete"), float64(2))
	equal(t, "files", done.at("projects", 0, "files"), float64(1))
	equal(t, "cleared", len(done.at("people").([]any)), 0)
	noJiraSecret(t, s, secret)
	var empty bool
	if err := s.db.QueryRow(t.Context(), "SELECT people='{}'::jsonb FROM jira_run").Scan(&empty); err != nil || !empty {
		t.Fatal("kept addresses after completion")
	}
	post(a, 200, "discard", done.at("id").(string), "")
	wait(a, "idle")
	post(a, 200, "check", "", login+`,"keys":["DEMO"]`)
	another := wait(a, "checked")
	post(a, 200, "discard", another.at("id").(string), "")
	if err := s.db.QueryRow(t.Context(), "SELECT NOT EXISTS(SELECT FROM jira_run)").Scan(&empty); err != nil || !empty {
		t.Fatal("discard kept the run")
	}
	equal(t, "taken", post(a, 200, "list", "", login).at("projects", 0, "reason"), "taken")
}

func noJiraSecret(t *testing.T, s *site, secret string) {
	ctx := t.Context()
	rows, err := s.db.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname=current_schema()")
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range names {
		var found bool
		err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE strpos(to_jsonb(t)::text,$1)>0)", secret).Scan(&found)
		if err != nil || found {
			t.Fatalf("check %s for secret: %v", table, err)
		}
	}
}
