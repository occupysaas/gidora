package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/occupysaas/gidora/internal/notifications"
)

const newsPath = "/rest/gidora/1/news"

// withLive answers on the same database, with streams. Stop ends them.
func withLive(s *site, live *notifications.Live) (stop func()) {
	s.t.Helper()
	live.DB = s.db
	handler, err := New(Config{App: fstest.MapFS{}, DB: s.db, FileLimit: fileLimit, Live: live})
	if err != nil {
		s.t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	s.url = srv.URL
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); live.Run(ctx) }()
	stop = func() { cancel(); <-done }
	// Closing waits until no stream is left.
	s.t.Cleanup(func() { stop(); srv.Close() })
	s.listening("")
	return stop
}

// listening waits until a process other than before listens.
func (s *site) listening(before string) (pid string) {
	s.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if err := s.db.QueryRow(s.t.Context(), `SELECT coalesce(max(pid::text), '') FROM pg_stat_activity
			WHERE datname = current_database() AND query = 'LISTEN gidora_news' AND state = 'idle' AND pid::text <> $1`, before).Scan(&pid); err != nil {
			s.t.Fatal(err)
		}
		if pid != "" {
			time.Sleep(50 * time.Millisecond) // until the process knows it too
			return pid
		}
	}
	s.t.Fatal("nobody listens for news")
	return ""
}

type stream struct {
	t       *testing.T
	events  chan string // closed when the stream ends
	changed chan string // what the events about changes say
	close   func()
}

func (c *client) listen() stream {
	t := c.site.t
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, "GET", c.site.url+newsPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "status of the stream", res.StatusCode, 200)
	equal(t, "type", res.Header.Get("Content-Type"), "text/event-stream")
	equal(t, "caching", res.Header.Get("Cache-Control"), "no-store, no-transform")
	s := stream{t, make(chan string, 100), make(chan string, 1000), cancel}
	go func() {
		defer close(s.events)
		defer func() { _ = res.Body.Close() }()
		lines := bufio.NewScanner(res.Body)
		for lines.Scan() {
			if lines.Text() == "event: changed" {
				lines.Scan()
				s.changed <- strings.TrimPrefix(lines.Text(), "data: ")
			} else if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				s.events <- name
			} else if text := lines.Text(); text != "" && text != "data: 1" {
				s.events <- "unexpected " + text
			}
		}
	}()
	t.Cleanup(cancel)
	s.next("begin", "news")
	return s
}

// next waits for an event, or for the end if want is empty.
func (s stream) next(what, want string) {
	s.t.Helper()
	select {
	case got := <-s.events:
		equal(s.t, what, got, want)
	case <-time.After(40 * time.Second):
		s.t.Fatalf("%s: nothing happened", what)
	}
}

func (s stream) silent(what string) {
	s.t.Helper()
	select {
	case got := <-s.events:
		s.t.Errorf("%s: got %q", what, got)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestNews(t *testing.T) {
	t.Parallel()
	l := newLimitedSite(t)
	allow(l.ada, l.role, "BROWSE_PROJECTS", "ASSIGNABLE_USER")
	withLive(l.site, &notifications.Live{})
	l.anonymous().want(401, "GET", newsPath, "")
	token := l.mei.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	l.withToken("mei@example.com", token).want(403, "GET", newsPath, "")

	mei, second, lea := l.mei.listen(), l.mei.listen(), l.lea.listen()
	hears := func(what string) {
		t.Helper()
		mei.next(what, "news")
		second.next(what+" in another tab", "news")
		lea.silent(what + ", someone else")
	}
	assign := func() {
		l.noam.want(204, "PUT", oneIssue+"/assignee", `{"accountId":null}`)
		l.noam.want(204, "PUT", oneIssue+"/assignee", `{"accountId":"`+l.site.mei+`"}`)
	}
	assign()
	hears("a new notification")
	first := l.mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)
	l.mei.want(204, "PUT", inbox+"/"+first, `{"read":true}`)
	hears("reading one")
	l.mei.want(204, "PUT", inbox+"/"+first, `{"read":true}`)
	mei.silent("reading it again")
	l.mei.want(204, "PUT", inbox+"/"+first, `{"read":false}`)
	hears("unread again")
	l.mei.want(204, "POST", inbox+"/read", `{"through":"`+first+`"}`)
	hears("reading all")

	comment := l.noam.want(201, "POST", itsComments, `{"body":`+mentioning(l.site.mei)+`}`).at("id").(string)
	hears("a mention")
	l.noam.want(200, "PUT", itsComments+"/"+comment, limitedBody(mentioning(l.site.mei), `{"type":"role","value":"Member"}`))
	hears("a comment that became limited")

	l.ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	hears("a project in the trash")
	l.ada.want(200, "POST", restorePath(l.trashed("DEMO")), `{}`)
	hears("a project that came back")
	l.ada.want(204, "DELETE", demoMembers+"/"+l.site.mei, "")
	hears("a project that Mei left")
}

func TestNewsEndsWithTheSession(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	withLive(s, &notifications.Live{})
	stays := ada.listen()

	other := s.signIn("mei@example.com")
	ending, staying := mei.listen(), other.listen()
	mei.want(204, "DELETE", "/rest/gidora/1/session", "")
	ending.next("signing out", "")
	staying.next("another browser", "news")

	ending = s.signIn("mei@example.com").listen()
	other.want(204, "PUT", passwordPath, `{"current":"`+password+`","password":"`+password+`"}`)
	ending.next("a new password", "")
	staying.next("the browser with the new password", "news")

	ending = noam.listen()
	ada.want(204, "PUT", peoplePath+"/"+noamID, `{"active":false}`)
	ending.next("deactivation", "")

	// Nothing tells of a session that has expired, so a beat must notice.
	late := other.listen()
	s.exec("UPDATE sessions SET expires_at = now() WHERE account_id = $1", s.mei)
	late.next("expiry", "")
	stays.next("Ada", "beat")
}

func TestNewsLimits(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	mei.want(503, "GET", newsPath, "")
	stop := withLive(s, &notifications.Live{PerAccount: 2, Total: 3})
	first, _ := mei.listen(), mei.listen()
	mei.want(429, "GET", newsPath, "")
	last := ada.listen()
	noam.want(503, "GET", newsPath, "")

	first.close()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		// The handler has left when a new stream is accepted.
		res, err := func() (*http.Response, error) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, "GET", s.url+newsPath, nil)
			if err != nil {
				return nil, err
			}
			return noam.http.Do(req)
		}()
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode == 200 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("a closed stream still counts")
		}
	}

	stop()
	last.next("the server stops", "")
	mei.want(503, "GET", newsPath, "")
}

func TestNewsAfterTheDatabaseWasAway(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	withLive(s, &notifications.Live{})
	open := mei.listen()
	pid := s.listening("")
	s.exec("SELECT pg_terminate_backend($1::int)", pid)
	s.listening(pid)
	open.next("something may have been missed", "news")
	select {
	case got := <-open.changed:
		equal(t, "changes that may have been missed", got, "[]")
	case <-time.After(40 * time.Second):
		t.Error("changes may have been missed, and nobody said so")
	}
	ada.want(201, "POST", issuePath, newIssueBody("One"))
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.mei+`"}`)
	open.next("a new notification", "news")
}
