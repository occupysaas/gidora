package jira

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/projects"
)

// Runner owns the page's work beyond the lifetime of a request.
type Runner struct {
	Transport http.RoundTripper
	db        *pgxpool.Pool
	limit     int64
	mu        sync.Mutex
	closing   bool
	cancel    context.CancelFunc
	done      chan struct{}
}

func (s *Runner) Routes(mux *http.ServeMux, a *auth.Service, limit int64) {
	s.db, s.limit = a.DB, limit
	const path = "/rest/gidora/1/jira-import"
	mux.HandleFunc("GET "+path, a.Require(s.handle))
	mux.HandleFunc("POST "+path, a.Require(s.handle))
}

func (s *Runner) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closing = true
	done := s.done
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

var conflict = httpapi.Fail(409, "conflict")
var forbidden = httpapi.Fail(403, "administrator")

func (s *Runner) handle(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Active || !u.Administrator || r.Header.Get("Authorization") != "" {
		return forbidden
	}
	ctx := r.Context()
	var state api.JiraRun
	var err error
	if r.Method == http.MethodPost {
		in, e := httpapi.Read[api.JiraAction](w, r)
		if e != nil {
			return e
		}
		state, err = s.change(ctx, u.AccountID, in)
	} else {
		var job run
		job, err = s.load(ctx, u.AccountID, false)
		state = job.JiraRun
	}
	if err != nil {
		var known *httpapi.Error
		if errors.As(err, &known) {
			return known
		}
		return httpapi.Fail(500, "failed")
	}
	httpapi.JSON(w, 200, state)
	return nil
}

type run struct {
	api.JiraRun
	importing bool
	known     people
}

func idle() api.JiraRun {
	return api.JiraRun{Step: "idle", Projects: []api.JiraProject{}, People: []api.JiraPerson{}}
}

// The lock belongs to the connection that started this attempt. A new
// connection taking the same lock after a crash must not revive it.
const aliveSQL = `EXISTS(SELECT FROM pg_locks WHERE locktype='advisory' AND granted AND pid=owner
 AND classid=712405 AND objid='jira_run'::regclass::oid AND objsubid=2)`

func (s *Runner) load(ctx context.Context, viewer string, forChange bool) (run, error) {
	j := run{JiraRun: idle(), known: people{}}
	var alive bool
	err := s.db.QueryRow(ctx, `SELECT id,site,email::text,step,importing,problem,projects,
 CASE WHEN $1 OR step='checked' THEN people ELSE '{}'::jsonb END, `+aliveSQL+`
 FROM jira_run`, forChange).Scan(&j.Id, &j.Site, &j.Email, &j.Step, &j.importing, &j.Problem, &j.Projects, &j.known, &alive)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, nil
	}
	if err != nil {
		return j, err
	}
	if alive && !forChange {
		// Don't offer resume or start until the previous worker has unlocked.
		j.Step = "checking"
		if j.importing {
			j.Step = "importing"
		}
	} else if j.Step == "checking" || j.Step == "importing" {
		j.Step = "paused"
	}
	if forChange {
		return j, nil
	}
	if j.Step == "checked" {
		err = j.match(ctx, s.db, viewer, nil)
	}
	if j.importing {
		for i := range j.Projects {
			p := &j.Projects[i]
			if j.Step != "done" {
				p.Findings = []api.JiraFinding{}
			}
			err = s.db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE m.kind='issue'),count(*) FILTER(WHERE m.kind='attachment'),count(*) FILTER(WHERE m.kind IN ('weblinks','weblinks_denied')),
 coalesce(max(j.accounts_created),0),coalesce(bool_or(j.state='done'),false)
 FROM jira_imports j LEFT JOIN jira_ids m ON m.project_id=j.project_id
 WHERE j.site=$1 AND j.project_id=project_with_key($2) AND j.project_id IN (SELECT visible_projects($3))`, j.Site, p.Key, viewer).Scan(&p.Issues, &p.Files, &p.Complete, &p.Accounts, &p.Done)
			if err != nil {
				return j, err
			}
		}
	}
	return j, err
}

func validEmail(value string) bool {
	a, err := mail.ParseAddress(value)
	return err == nil && a.Address == value && !strings.ContainsAny(value, ": \r\n")
}

// A previously mapped ID always wins over an address, just as in match during import.
func (j *run) match(ctx context.Context, db *pgxpool.Pool, viewer string, addresses map[string]string) error {
	j.People = []api.JiraPerson{}
	var ids, emails []string
	for _, id := range slices.Sorted(maps.Keys(j.known)) {
		if j.known[id].EmailAddress != "" {
			continue
		}
		ids = append(ids, id)
		emails = append(emails, strings.TrimSpace(addresses[id]))
	}
	rows, err := db.Query(ctx, `SELECT a.id,lower(a.email),coalesce(m.local_id,''),coalesce(u.display_name,'')
 FROM unnest($1::text[],$2::text[]) WITH ORDINALITY a(id,email,n)
 LEFT JOIN jira_ids m ON m.site=$3 AND m.kind='person' AND m.jira_id=a.id
 LEFT JOIN users u ON email_matches(u.email, a.email) AND u.account_id IN (SELECT visible_users($4))
 ORDER BY n`, ids, emails, j.Site, viewer)
	if err != nil {
		return err
	}
	var id, email, mapped, name string
	used := 0
	_, err = pgx.ForEachRow(rows, []any{&id, &email, &mapped, &name}, func() error {
		if mapped != "" {
			return nil
		}
		person := j.known[id]
		if _, ok := addresses[id]; ok {
			used++
			person.EmailAddress = email
			if person.EmailAddress != "" && !validEmail(person.EmailAddress) {
				return httpapi.Invalid(map[string]string{"address." + id: "email"})
			}
			j.known[id] = person
		}
		j.People = append(j.People, api.JiraPerson{Id: id, Name: person.DisplayName, Email: person.EmailAddress, Match: name})
		return nil
	})
	if err == nil && used != len(addresses) {
		return conflict
	}
	return err
}

var cloud = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.atlassian\.net$`)

func (s *Runner) client(site, email, token string) (*Client, error) {
	if !cloud.MatchString(site) {
		return nil, httpapi.Invalid(map[string]string{"site": "site"})
	}
	if !validEmail(email) {
		return nil, httpapi.Invalid(map[string]string{"email": "email"})
	}
	c, err := New(site, email, token)
	if err != nil {
		return nil, httpapi.Invalid(map[string]string{"token": "token"})
	}
	c.FileLimit = s.limit
	if s.Transport != nil {
		c.FileTransport = s.Transport
	}
	c.http.Transport = c.FileTransport
	return c, nil
}

func (s *Runner) list(ctx context.Context, viewer string, c *Client) (api.JiraRun, error) {
	defer c.http.CloseIdleConnections()
	defer func() { c.token = "" }()
	j := idle()
	j.Step, j.Site, j.Email = "choose", c.site, c.email
	if _, err := c.identity(ctx); err != nil {
		return j, httpapi.Fail(502, problem(err))
	}
	err := values(ctx, c, platform+"project/search", url.Values{}, func(p Project) error {
		reason := ""
		if !projects.ValidKey(p.Key) {
			reason = "invalidKey"
		} else if used, err := KeyTaken(ctx, s.db, viewer, p.Key); err != nil {
			return err
		} else if used {
			reason = "taken"
		}
		j.Projects = append(j.Projects, api.JiraProject{Key: p.Key, Name: p.Name, Reason: reason, Findings: []api.JiraFinding{}})
		return nil
	})
	if err != nil {
		return j, httpapi.Fail(502, problem(err))
	}
	return j, nil
}

func (s *Runner) change(ctx context.Context, viewer string, in api.JiraAction) (api.JiraRun, error) {
	empty := idle()
	if in.Action == "stop" {
		tag, err := s.db.Exec(ctx, "UPDATE jira_run SET stop=true WHERE id=$1 AND step IN ('checking','importing')", in.Id)
		if err != nil {
			return empty, err
		}
		if tag.RowsAffected() == 0 {
			return empty, conflict
		}
		j, err := s.load(ctx, viewer, false)
		return j.JiraRun, err
	}
	pooled, err := s.db.Acquire(ctx)
	if err != nil {
		return empty, err
	}
	conn := pooled.Hijack()
	started, locked := false, false
	defer func() {
		if !started {
			if locked {
				conn.Exec(context.Background(), "SELECT pg_advisory_unlock(712405,'jira_run'::regclass::int)")
			}
			conn.Close(context.Background())
		}
	}()
	var active bool
	err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(712405,'jira_run'::regclass::int),
 EXISTS(SELECT FROM users WHERE account_id=$1 AND active AND administrator)`, viewer).Scan(&locked, &active)
	if err != nil {
		return empty, err
	}
	if !active {
		return empty, forbidden
	}
	if !locked {
		return empty, conflict
	}
	j, err := s.load(ctx, viewer, true)
	if err != nil {
		return empty, err
	}
	if in.Id != j.Id {
		return empty, conflict
	}
	switch in.Action {
	case "discard":
		if j.Step == "idle" {
			return empty, conflict
		}
		_, err = conn.Exec(ctx, "DELETE FROM jira_run WHERE id=$1", in.Id)
		return empty, err
	case "list", "check":
		if j.Step != "idle" {
			return empty, conflict
		}
		j.Site = strings.ToLower(in.Site)
		if err := conn.QueryRow(ctx, "SELECT lower($1)", in.Email).Scan(&j.Email); err != nil {
			return empty, err
		}
		if in.Action == "check" {
			if validateKeys(in.Keys) != nil {
				return empty, httpapi.Invalid(map[string]string{"keys": "invalidKey"})
			}
			seen := map[string]bool{}
			for _, key := range in.Keys {
				used, err := KeyTaken(ctx, s.db, viewer, key)
				if err != nil {
					return empty, err
				}
				if seen[key] || used {
					return empty, httpapi.Invalid(map[string]string{"keys": "taken"})
				}
				seen[key] = true
				j.Projects = append(j.Projects, api.JiraProject{Key: key, Findings: []api.JiraFinding{}})
			}
		}
	case "start", "match":
		if j.Step != "checked" {
			return empty, conflict
		}
		if err := j.match(ctx, s.db, viewer, in.Addresses); err != nil {
			return empty, err
		}
		if in.Action == "match" {
			return j.JiraRun, nil
		}
		j.importing = true
	case "resume":
		if j.Step != "paused" && j.Step != "failed" {
			return empty, conflict
		}
	default:
		return empty, httpapi.Fail(400, "action")
	}
	c, err := s.client(j.Site, j.Email, in.Token)
	if err != nil {
		return empty, err
	}
	if in.Action == "list" {
		return s.list(ctx, viewer, c)
	}
	j.Id, j.Step, j.Problem = rand.Text(), "checking", ""
	j.People = []api.JiraPerson{}
	if j.importing {
		j.Step = "importing"
	}
	for i := range j.Projects {
		p := &j.Projects[i]
		if in.Action == "start" && p.Issues > 0 {
			p.Estimate = p.Issues // The check has counted them.
		}
		p.Issues = 0
		if in.Action != "resume" || !j.importing {
			p.Findings = []api.JiraFinding{}
		}
	}
	tag, err := conn.Exec(ctx, `INSERT INTO jira_run(id,owner,site,email,started_by,step,importing,projects,people)
 SELECT $1,pg_backend_pid(),$2,$3,account_id,$5,$6,$7,$8 FROM users
 WHERE account_id=$4 AND active AND administrator
 ON CONFLICT(singleton) DO UPDATE SET id=excluded.id,owner=excluded.owner,step=excluded.step,
 importing=excluded.importing,projects=excluded.projects,people=excluded.people,problem='',stop=false,
 started_by=excluded.started_by,started_at=now(),ended_at=NULL`, j.Id, j.Site, j.Email, viewer, j.Step, j.importing, j.Projects, j.known)
	if err != nil {
		return empty, err
	}
	if tag.RowsAffected() != 1 {
		return empty, forbidden
	}
	result := j.JiraRun
	result.Projects = slices.Clone(j.Projects)
	for i := range result.Projects {
		result.Projects[i].Findings = []api.JiraFinding{}
	}
	// Shutdown must never wait for a database query while holding the mutex.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return empty, conflict
	}
	work, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	started = true
	go func() {
		defer close(done)
		defer conn.Close(context.Background())
		defer c.http.CloseIdleConnections()
		defer cancel()
		s.work(work, cancel, conn, c, viewer, &j)
	}()
	return result, nil
}

func problem(err error) string {
	switch {
	case errors.Is(err, credentials):
		return "credentials"
	case errors.Is(err, denied), errors.Is(err, missing):
		return "access"
	case errors.Is(err, taken):
		return "taken"
	case errors.Is(err, changed):
		return "changed"
	case errors.Is(err, badAddress):
		return "badAddress"
	}
	return "problem"
}

func (s *Runner) work(ctx context.Context, cancel context.CancelFunc, conn *pgx.Conn, c *Client, viewer string, j *run) {
	// A stop can arrive on another server, even during a long Retry-After.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				var stop bool
				if err := s.db.QueryRow(ctx, "SELECT stop OR NOT "+aliveSQL+" FROM jira_run WHERE id=$1", j.Id).Scan(&stop); err != nil || stop {
					cancel()
					return
				}
			}
		}
	}()
	var keys []string
	byKey := map[string]*api.JiraProject{}
	for i := range j.Projects {
		p := &j.Projects[i]
		keys = append(keys, p.Key)
		byKey[p.Key] = p
	}
	c.progress = func(key string, count, estimate int) error {
		p := byKey[key]
		p.Issues, p.Estimate = count, estimate
		_, err := conn.Exec(ctx, "UPDATE jira_run SET projects=$1 WHERE id=$2", j.Projects, j.Id)
		return err
	}
	c.reported = func(r *report) {
		p := byKey[r.project.Key]
		p.Name = r.project.Name
		if !j.importing {
			p.Estimate = r.estimate
		}
		p.Findings = r.results()
		if c.FileLimit == 0 {
			p.Findings = append(p.Findings, api.JiraFinding{Group: "notes", Code: "filesOff", Args: []string{}})
		}
	}
	var err error
	if j.importing {
		err = c.importProjects(ctx, keys, j.known, viewer, conn, io.Discard)
	} else {
		err = c.Check(ctx, keys, "", s.db, io.Discard)
	}
	c.token = ""
	switch {
	case err != nil && ctx.Err() != nil:
		j.Step = "paused"
	case err != nil:
		j.Step, j.Problem = "failed", problem(err)
	case j.importing:
		j.Step, j.known = "done", people{}
	default:
		j.Step, j.known = "checked", c.checked
	}
	cancel()
	<-stopped
	// Cancellation during SQL may close the locked connection. A missing lock
	// also reads as paused. Never overwrite a newer attempt.
	finish, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if _, err := s.db.Exec(finish, "UPDATE jira_run SET step=$1,problem=$2,projects=$3,people=$4,ended_at=now() WHERE id=$5", j.Step, j.Problem, j.Projects, j.known, j.Id); err != nil {
		slog.Error("Could not save Jira import state. The run will appear paused.")
	}
}
