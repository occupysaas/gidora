package issues

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/worktime"
)

func (s *Service) WorklogRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issue/{issueIdOrKey}/worklog"
	mux.HandleFunc("GET "+path, s.Auth.Require(s.worklogs))
	mux.HandleFunc("POST "+path, s.Auth.Require(s.changeWork))
	mux.HandleFunc("PUT "+path+"/{id}", s.Auth.Require(s.changeWork))
	mux.HandleFunc("DELETE "+path+"/{id}", s.Auth.Require(s.changeWork))
	for _, method := range []string{"GET", "PUT"} {
		mux.HandleFunc(method+" /rest/api/3/configuration/timetracking/options", s.Auth.Require(trackingOptions))
	}
	mux.HandleFunc("GET /rest/api/3/worklog/updated", s.Auth.Require(s.changedWork))
	mux.HandleFunc("GET /rest/api/3/worklog/deleted", s.Auth.Require(s.changedWork))
	mux.HandleFunc("POST /rest/api/3/worklog/list", s.Auth.Require(s.workByID))
	mux.HandleFunc("POST /rest/internal/api/latest/worklog/bulk", s.Auth.Require(s.workKeys))
}

func trackingOptions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	options := api.TimeTrackingConfiguration{WorkingHoursPerDay: 8, WorkingDaysPerWeek: 5, DefaultUnit: "minute", TimeFormat: "pretty"}
	if r.Method == "PUT" {
		if !u.Administrator {
			return httpapi.Fail(403, "Only administrators can set time tracking options.")
		}
		in, err := httpapi.Read[api.TimeTrackingConfiguration](w, r)
		if err != nil {
			return err
		}
		if in != options {
			return httpapi.Fail(400, "Use five eight-hour days, minutes and pretty formatting.")
		}
	}
	httpapi.JSON(w, 200, options)
	return nil
}

var workFrom = ` FROM worklogs w JOIN issues i ON i.id = w.issue_id
 LEFT JOIN roles r ON r.id = w.role_id LEFT JOIN groups g ON g.id = w.group_id
 WHERE ` + access.VisibleIssue("i", "$1") + " AND " + access.VisibleComment("w", "i", "$1")

func readWork(ctx context.Context, db metadata.Querier, origin string, u auth.User, rest string, args ...any) ([]api.Worklog, error) {
	rows, err := db.Query(ctx, `SELECT w.id::text, w.issue_id::text, w.author_account_id, w.editor, w.started, w.seconds, w.body, w.created_at, w.updated_at,
        w.visibility, coalesce(r.name, g.name, ''), coalesce(r.name, g.id::text)`+workFrom+" AND NOT w.deleted "+rest, append([]any{u.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	var ids []string
	logs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l api.Worklog, err error) {
		var author, editor string
		var body json.RawMessage
		var v api.Visibility
		err = row.Scan(&l.Id, &l.IssueId, &author, &editor, &l.Started, &l.TimeSpentSeconds, &body, &l.Created, &l.Updated, &v.Type, &v.Value, &v.Identifier)
		if err != nil {
			return l, err
		}
		ids = append(ids, author, editor)
		// These replace what the generated type writes.
		l.AdditionalProperties = map[string]any{}
		for field, at := range map[string]*time.Time{"started": l.Started, "created": l.Created, "updated": l.Updated} {
			*at = at.UTC()
			l.AdditionalProperties[field] = at.Format(TimeFormat)
		}
		l.Self = new(origin + "/rest/api/3/issue/" + *l.IssueId + "/worklog/" + *l.Id)
		l.TimeSpent = new(worktime.Format(*l.TimeSpentSeconds))
		if body != nil {
			l.Comment = body
		}
		if v.Type != nil {
			l.Visibility = &v
		}
		return l, nil
	})
	if err != nil {
		return nil, err
	}
	people, err := auth.ReadUsers(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	person := func(id string) *api.UserDetails {
		p := people[id].API(origin, u)
		return &api.UserDetails{AccountId: p.AccountId, DisplayName: p.DisplayName, Active: p.Active, Self: p.Self, AccountType: (*string)(p.AccountType), TimeZone: p.TimeZone, EmailAddress: p.EmailAddress}
	}
	for n := range logs {
		logs[n].Author = person(ids[2*n])
		logs[n].UpdateAuthor = person(ids[2*n+1])
	}
	return logs, nil
}

var noWork = httpapi.Fail(404, "The worklog was not found.")

// ReadWorklog checks issue and worklog visibility together, also at webhook delivery.
func ReadWorklog(ctx context.Context, db metadata.Querier, origin string, u auth.User, issue, id int64) (api.Worklog, error) {
	logs, err := readWork(ctx, db, origin, u, "AND i.id = $2 AND w.id = $3", issue, id)
	if err != nil {
		return api.Worklog{}, err
	}
	if len(logs) == 0 {
		return api.Worklog{}, noWork
	}
	return logs[0], nil
}

func (s *Service) GetWorklog(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	l, err := ReadWorklog(r.Context(), s.DB, s.Auth.Origin(r), u, i.id, id)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, l)
	return nil
}

func (s *Service) worklogs(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q, ctx := r.URL.Query(), r.Context()
	start, size, err := httpapi.Page(q, 100, 100)
	if err != nil {
		return err
	}
	if start > 2147483647 {
		return httpapi.Fail(400, "Invalid startAt.")
	}
	args := []any{u.AccountID, int64(0)}
	filter := " AND i.id = $2"
	for _, key := range []string{"startedAfter", "startedBefore"} {
		if !q.Has(key) {
			continue
		}
		n, err := strconv.ParseInt(q.Get(key), 10, 64)
		if err != nil || n < -62135596800000 || n > 253402300799999 {
			return httpapi.Fail(400, "Invalid start time.")
		}
		op := ">="
		if key == "startedBefore" {
			op = "<"
		}
		args = append(args, time.UnixMilli(n))
		filter += fmt.Sprintf(" AND w.started %s $%d", op, len(args))
	}
	var total int32
	var logs []api.Worklog
	err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		i, err := find(r, tx, u)
		if err != nil {
			return err
		}
		args[1] = i.id
		if err = tx.QueryRow(ctx, "SELECT count(*)"+workFrom+" AND NOT w.deleted"+filter, args...).Scan(&total); err != nil {
			return err
		}
		filter += fmt.Sprintf(" ORDER BY w.started, w.id LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
		logs, err = readWork(ctx, tx, s.Auth.Origin(r), u, filter, append(args[1:], size, start)...)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.PageOfWorklogs{StartAt: new(int32(start)), MaxResults: &size, Total: &total, Worklogs: &logs})
	return nil
}

func (s *Service) workByID(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.WorklogIdsRequestBean](w, r)
	if err != nil {
		return err
	}
	if len(in.Ids) == 0 || len(in.Ids) > 1000 {
		return httpapi.Fail(400, "Send between 1 and 1000 IDs.")
	}
	logs, err := readWork(r.Context(), s.DB, s.Auth.Origin(r), u, "AND w.id = ANY($2) ORDER BY w.id", in.Ids)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, logs)
	return nil
}

func (s *Service) workKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.BulkWorklogKeyRequestBean](w, r)
	if err != nil {
		return err
	}
	if in.Requests == nil || len(*in.Requests) == 0 || len(*in.Requests) > 1000 {
		return httpapi.Fail(400, "Send between 1 and 1000 pairs.")
	}
	var issues, ids []int64
	for _, p := range *in.Requests {
		if p.IssueId == nil || p.WorklogId == nil {
			return httpapi.Fail(400, "Send issue and worklog IDs.")
		}
		issues = append(issues, *p.IssueId)
		ids = append(ids, *p.WorklogId)
	}
	rows, err := s.DB.Query(r.Context(), "SELECT i.id, w.id"+workFrom+" AND NOT w.deleted AND (i.id,w.id) IN (SELECT * FROM unnest($2::bigint[],$3::bigint[])) ORDER BY w.id", u.AccountID, issues, ids)
	if err != nil {
		return err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.WorklogKeyResult])
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.BulkWorklogKeyResponseBean{Worklogs: &keys})
	return nil
}

func (s *Service) changedWork(w http.ResponseWriter, r *http.Request, u auth.User) error {
	since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	if err != nil || since < 0 || since > 253402300799999 {
		return httpapi.Fail(400, "Send since in milliseconds.")
	}
	ctx := r.Context()
	values := []api.ChangedWorklog{}
	until, last := since, true
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Wait for earlier stamps to commit before advancing the cursor.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(712408)"); err != nil {
			return err
		}
		// A cursor cannot divide a millisecond. Keep the last stamp's ties
		// together and check whether any entry follows the page.
		rows, err := tx.Query(ctx, `SELECT id, updated_at, final_row FROM (
			SELECT w.id, w.updated_at, lead(w.id) OVER (ORDER BY w.updated_at, w.id) IS NULL AS final_row`+workFrom+`
			AND w.deleted = $2 AND w.updated_at >= $3
			ORDER BY date_trunc('milliseconds', w.updated_at) FETCH FIRST 1000 ROWS WITH TIES
		) page ORDER BY updated_at, id`, u.AccountID, r.URL.Path == "/rest/api/3/worklog/deleted", time.UnixMilli(since))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var updated time.Time
			if err := rows.Scan(&id, &updated, &last); err != nil {
				return err
			}
			until = updated.UnixMilli()
			values = append(values, api.ChangedWorklog{WorklogId: &id, UpdatedTime: new(until)})
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	out := api.ChangedWorklogs{Since: &since, Self: new(s.Auth.Origin(r) + r.URL.RequestURI()), LastPage: &last, Until: &until}
	if !last {
		out.NextPage = new(fmt.Sprintf("%s%s?since=%d", s.Auth.Origin(r), r.URL.Path, until+1))
	}
	out.Values = &values
	httpapi.JSON(w, 200, out)
	return nil
}
