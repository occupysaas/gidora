package notifications

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
)

// Pages of boards and issues hear which issues changed, and read those
// themselves. Everyone only hears about issues that they can see.

const (
	// What happens in this time is asked about and sent together.
	gather = time.Second
	// With more changed issues than this, only the project is named.
	manyIssues = 50
)

// audience is what decides who can see an issue. Reporter and assignee only
// count, and are only set, if it has a level.
type audience struct {
	project, level     int64
	reporter, assignee string
}

// changes are the changed issues by project. With nil, anything in the project
// may have changed.
type changes map[int64]map[int64]bool

func (c changes) add(project, issue int64) {
	issues, known := c[project]
	switch {
	case known && issues == nil:
	case issue == 0 || len(issues) >= manyIssues && !issues[issue]:
		c[project] = nil
	case !known:
		c[project] = map[int64]bool{issue: true}
	default:
		issues[issue] = true
	}
}

// text is what a stream sends. An empty list means that anything may have changed.
func (c changes) text() string {
	type entry struct {
		Project string   `json:"project"`
		Issues  []string `json:"issues,omitempty"`
	}
	list := make([]entry, 0, len(c))
	for project, issues := range c {
		e := entry{Project: strconv.FormatInt(project, 10)}
		for issue := range issues {
			e.Issues = append(e.Issues, strconv.FormatInt(issue, 10))
		}
		slices.Sort(e.Issues)
		list = append(list, e)
	}
	slices.SortFunc(list, func(a, b entry) int { return len(a.Project) - len(b.Project) })
	text, _ := json.Marshal(list) // strings always work
	return string(text)
}

// heard keeps a message from the database until the next round.
func (l *Live) heard(message string) {
	var a audience
	var issue int64
	if err := json.Unmarshal([]byte(message), &[]any{&a.project, &issue, &a.level, &a.reporter, &a.assignee}); err != nil {
		slog.Error("a change from the database can't be read", "error", err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total == 0 {
		return
	}
	if l.changed == nil {
		l.changed = map[audience]changes{}
	}
	if l.changed[a] == nil {
		l.changed[a] = changes{}
	}
	l.changed[a].add(a.project, issue)
	tell(l.wake)
}

// passOn tells the streams about changes until ctx ends.
func (l *Live) passOn(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.wake:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(gather):
		}
		l.mu.Lock()
		changed := l.changed
		l.changed = nil
		accounts := make([]string, 0, len(l.streams))
		for account := range l.streams {
			accounts = append(accounts, account)
		}
		l.mu.Unlock()
		if len(changed) == 0 || len(accounts) == 0 {
			continue
		}
		seen, err := l.whoSees(ctx, accounts, changed)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Warn("who can see a change isn't known, so all open pages will be read again", "error", err)
		}
		l.mu.Lock()
		if err != nil {
			l.tellAnything()
		}
		for account, news := range seen {
			for s := range l.streams[account] {
				for project, issues := range news {
					if issues == nil {
						s.add(project, 0)
					}
					for issue := range issues {
						s.add(project, issue)
					}
				}
				tell(s.change)
			}
		}
		l.mu.Unlock()
	}
}

// whoSees asks once for all accounts and changes.
func (l *Live) whoSees(ctx context.Context, accounts []string, changed map[audience]changes) (map[string]changes, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	audiences := make([]audience, 0, len(changed))
	var projects, levels []int64
	var reporters, assignees []string
	for a := range changed {
		audiences = append(audiences, a)
		projects, levels = append(projects, a.project), append(levels, a.level)
		reporters, assignees = append(reporters, a.reporter), append(assignees, a.assignee)
	}
	rows, err := l.DB.Query(ctx, `SELECT u.account_id, i.n FROM users u CROSS JOIN (
			SELECT n, project_id, nullif(level, 0) AS level_id, reporter_account_id, nullif(assignee, '') AS assignee_account_id
			FROM unnest($2::bigint[], $3::bigint[], $4::text[], $5::text[]) WITH ORDINALITY AS c (project_id, level, reporter_account_id, assignee, n)) i
		WHERE u.account_id = ANY($1) AND u.active AND `+access.SeesIssue("i", "u", "= ANY($1)"), accounts, projects, levels, reporters, assignees)
	if err != nil {
		return nil, err
	}
	seen := map[string]changes{}
	var account string
	var n int64
	_, err = pgx.ForEachRow(rows, []any{&account, &n}, func() error {
		if seen[account] == nil {
			seen[account] = changes{}
		}
		for project, issues := range changed[audiences[n-1]] {
			if issues == nil {
				seen[account].add(project, 0)
			}
			for issue := range issues {
				seen[account].add(project, issue)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return seen, nil
}

// add notes a change for the next event. The caller holds the lock.
func (s *stream) add(project, issue int64) {
	if s.anything {
		return
	}
	if s.changes == nil {
		s.changes = changes{}
	}
	s.changes.add(project, issue)
}

// tellAnything has every page read again, spread over some seconds. The caller
// holds the lock.
func (l *Live) tellAnything() {
	for _, streams := range l.streams {
		for s := range streams {
			s.anything, s.changes = true, nil
			time.AfterFunc(rand.N(spread), func() { tell(s.change) })
		}
	}
}

// take returns what to send, and starts anew. It's empty if that went along with
// the last event.
func (l *Live) take(s *stream) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	text := ""
	if s.anything {
		text = "[]"
	} else if len(s.changes) > 0 {
		text = s.changes.text()
	}
	s.anything, s.changes = false, nil
	return text
}
