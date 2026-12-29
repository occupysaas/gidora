package issues

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) BulkRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/bulk/issues/"
	for _, action := range []string{"delete", "watch", "unwatch", "fields", "transition"} {
		mux.HandleFunc("POST "+path+action, s.Auth.Require(s.submitBulk))
	}
	mux.HandleFunc("POST "+path+"move", s.Auth.Require(s.submitMove))
	mux.HandleFunc("POST /rest/gidora/1/bulk/archive", s.Auth.Require(s.submitBulk))
	mux.HandleFunc("GET "+path+"fields", s.Auth.Require(s.bulkOptions))
	mux.HandleFunc("GET "+path+"transition", s.Auth.Require(s.bulkOptions))
	mux.HandleFunc("GET /rest/api/3/bulk/queue/{taskId}", s.Auth.Require(s.bulkProgress))
	mux.HandleFunc("GET /rest/api/3/task/{taskId}", s.Auth.Require(s.bulkProgress))
	mux.HandleFunc("POST /rest/api/3/task/{taskId}/cancel", s.Auth.Require(s.bulkCancel))
	mux.HandleFunc("GET /rest/gidora/1/bulk", s.Auth.Require(s.bulkProgress))
	mux.HandleFunc("POST /rest/api/3/issue/bulk", s.Auth.Require(s.createIssues))
	mux.HandleFunc("POST /rest/api/3/issue/bulkfetch", s.Auth.Require(s.bulkFetch))
	mux.HandleFunc("POST /rest/api/3/issue/watching", s.Auth.Require(s.bulkWatching))
}

var badBulk = httpapi.Fail(400, "Choose issues and supply the values for the selected action.")
var noJob = httpapi.Fail(404, "The task was not found.")

func validNames(names []string, limit int) bool {
	if len(names) == 0 || len(names) > limit {
		return false
	}
	for _, name := range names {
		if strings.TrimSpace(name) == "" || strings.ContainsRune(name, 0) {
			return false
		}
	}
	return true
}

func issueNames(names []string) ([]int64, []string, []int) {
	ids := make([]int64, len(names))
	keys := make([]string, len(names))
	numbers := make([]int, len(names))
	for n, name := range names {
		if parts := keyPattern.FindStringSubmatch(strings.ToUpper(name)); parts != nil {
			keys[n] = parts[1]
			numbers[n], _ = strconv.Atoi(parts[2])
		} else if id, err := strconv.ParseInt(name, 10, 64); err == nil {
			ids[n] = id
		}
	}
	return ids, keys, numbers
}

var namedIssues = `SELECT coalesce(i.id,0)
		FROM unnest($2::bigint[],$3::text[],$4::integer[]) WITH ORDINALITY a(id,key,number,pos)
		LEFT JOIN issues i ON i.id=CASE WHEN a.key<>'' THEN issue_with_key(a.key,a.number) ELSE a.id END
		AND ` + access.VisibleIssue("i", "$1")

// Resolve the whole list in one snapshot. Zero stands for either missing
// or hidden. Never save the caller's key as a result.
func (s *Service) bulkIDs(r *http.Request, u auth.User, names []string) ([]int64, error) {
	ids, keys, numbers := issueNames(names)
	rows, err := s.DB.Query(r.Context(), namedIssues+" ORDER BY a.pos", u.AccountID, ids, keys, numbers)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (s *Service) submitBulk(w http.ResponseWriter, r *http.Request, u auth.User) error {
	action := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	var names, moves []string
	var notify *bool
	var edits input
	switch action {
	case "transition":
		body, err := httpapi.Read[api.IssueBulkTransitionPayload](w, r)
		if err != nil {
			return err
		}
		notify = body.SendBulkNotification
		for _, group := range valuesOf(body.BulkTransitionInputs) {
			move := deref(group.TransitionId)
			if move == "" || len(move) > 128 || strings.ContainsRune(move, 0) || len(valuesOf(group.SelectedIssueIdsOrKeys)) == 0 {
				return badBulk
			}
			for _, name := range *group.SelectedIssueIdsOrKeys {
				names = append(names, name)
				moves = append(moves, move)
			}
		}
	case "fields":
		body, err := httpapi.Read[api.IssueBulkEditPayload](w, r)
		if err != nil {
			return err
		}
		names, notify = valuesOf(body.SelectedIssueIdsOrKeys), body.SendBulkNotification
		edits, err = bulkEdits(body)
		if err != nil {
			return err
		}
	default:
		body, err := httpapi.Read[api.IssueBulkDeletePayload](w, r)
		if err != nil {
			return err
		}
		names, notify = valuesOf(body.SelectedIssueIdsOrKeys), body.SendBulkNotification
	}
	return s.queueBulk(w, r, u, action, edits, notify, names, moves)
}

// queueBulk answers with a new job. moves has a word for each name about what to do
// with it, or is nil. Two names of one issue must agree.
func (s *Service) queueBulk(w http.ResponseWriter, r *http.Request, u auth.User, action string, edits any, notify *bool, names, moves []string) error {
	if !validNames(names, 1000) {
		return badBulk
	}
	ids, err := s.bulkIDs(r, u, names)
	if err != nil {
		return err
	}
	seen := map[int64]string{}
	var targets []int64
	var transitions []string
	for n, id := range ids {
		move := ""
		if moves != nil {
			move = moves[n]
		}
		if previous, ok := seen[id]; id != 0 && ok {
			if move != previous {
				return badBulk
			}
			continue
		}
		seen[id] = move
		targets = append(targets, id)
		transitions = append(transitions, move)
	}
	task, err := s.enqueue(r.Context(), u, action, edits, notify == nil || *notify, targets, transitions)
	if err != nil {
		return err
	}
	if task == "" {
		return httpapi.Fail(409, "A job is already running.")
	}
	httpapi.JSON(w, 201, api.SubmittedBulkOperation{TaskId: &task})
	return nil
}

// Archive queues a job that archives these issues for u, and returns its ID. It is
// empty if u has another job that still runs.
func (s *Service) Archive(ctx context.Context, u auth.User, ids []int64) (task string, err error) {
	return s.enqueue(ctx, u, "archive", input{}, false, ids, make([]string, len(ids)))
}

func (s *Service) enqueue(ctx context.Context, u auth.User, action string, edits any, notify bool, targets []int64, transitions []string) (task string, err error) {
	err = s.DB.QueryRow(ctx, `WITH job AS (
		INSERT INTO bulk_jobs(owner,action,edits,notify) VALUES ($1,$2,$3,$4)
		ON CONFLICT DO NOTHING RETURNING id
		), items AS (
		-- A move takes epics before the issues in them, and those before sub-tasks.
		INSERT INTO bulk_items(job,position,issue_id,transition,parent_id)
		SELECT job.id,row_number() OVER (ORDER BY CASE WHEN $2='move' THEN t.level END DESC NULLS LAST,a.pos),a.issue,a.move,
			CASE WHEN $2='move' THEN i.parent_id END
		FROM job CROSS JOIN unnest($5::bigint[],$6::text[]) WITH ORDINALITY a(issue,move,pos)
		LEFT JOIN issues i ON i.id=a.issue AND `+access.VisibleIssue("i", "$1")+` LEFT JOIN issue_types t ON t.id=i.type_id)
		SELECT id::text FROM job`, u.AccountID, action, edits, notify, targets, transitions).Scan(&task)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return task, err
}

func (s *Service) bulkCancel(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := strconv.ParseInt(r.PathValue("taskId"), 10, 64)
	if err != nil {
		return noJob
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		var done bool
		err := tx.QueryRow(r.Context(), `SELECT finished IS NOT NULL FROM bulk_jobs WHERE id=$1 AND owner=$2
		AND (finished IS NULL OR finished>=now()-interval '14 days') FOR UPDATE`, id, u.AccountID).Scan(&done)
		if errors.Is(err, pgx.ErrNoRows) {
			return noJob
		}
		if err != nil || done {
			return err
		}
		return finishBulk(r.Context(), tx, id, "CANCELLED")
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 202, struct{}{})
	return nil
}

type progress struct {
	api.BulkJob
	created, updated time.Time
	finished         *time.Time
	processed        []int64
	failures         map[string][]string
	hidden           int32
}

func (s *Service) bulkProgress(w http.ResponseWriter, r *http.Request, u auth.User) error {
	task := r.PathValue("taskId")
	var id int64
	if task != "" {
		n, err := strconv.ParseInt(task, 10, 64)
		if err != nil || n <= 0 {
			return noJob
		}
		id = n
	}
	rows, err := s.DB.Query(r.Context(), `SELECT j.id::text,j.action,j.status,j.created,j.updated,j.finished,
			b.failure,coalesce(i.id,0),coalesce(p.key||'-'||i.number,'')
		FROM (SELECT * FROM bulk_jobs WHERE owner=$1 AND ($2::bigint=0 OR id=$2)
			AND (finished IS NULL OR finished>=now()-interval '14 days') ORDER BY id DESC LIMIT 20) j
		JOIN bulk_items b ON b.job=j.id
		LEFT JOIN issues i ON i.id=b.issue_id AND `+access.VisibleIssue("i", "$1")+`
		LEFT JOIN projects p ON p.id=i.project_id ORDER BY j.id DESC,b.position`, u.AccountID, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	jobs := []api.BulkJob{}
	var p progress
	for rows.Next() {
		var job, action, status, key string
		var issueID int64
		var failure *string
		if err := rows.Scan(&job, &action, &status, &p.created, &p.updated, &p.finished, &failure, &issueID, &key); err != nil {
			return err
		}
		if job != p.Id {
			if p.Id != "" {
				jobs = append(jobs, p.BulkJob)
			}
			p.BulkJob = api.BulkJob{Id: job, Action: action, Status: status, Failures: []api.BulkFailure{}}
			p.processed = []int64{}
			p.failures = map[string][]string{}
			p.hidden = 0
		}
		switch {
		case failure == nil:
			p.Left++
		case *failure == "":
			p.Done++
			if issueID != 0 {
				p.processed = append(p.processed, issueID)
			}
		default:
			p.Failed++
			reason := *failure
			if issueID == 0 || reason == "missing" {
				reason, key = "missing", ""
				p.hidden++
			} else {
				p.failures[strconv.FormatInt(issueID, 10)] = []string{reason}
			}
			p.Failures = append(p.Failures, api.BulkFailure{Key: key, Reason: reason})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if p.Id != "" {
		jobs = append(jobs, p.BulkJob)
	}
	if task == "" {
		httpapi.JSON(w, 200, jobs)
		return nil
	}
	if p.Id == "" {
		return noJob
	}
	total := p.Done + p.Failed + p.Left
	percent := int64(100 * (p.Done + p.Failed) / total)
	if strings.HasPrefix(r.URL.Path, "/rest/api/3/task/") {
		result := api.TaskProgressBeanObject{
			Id: p.Id, Self: s.Auth.Origin(r) + r.URL.Path, Status: api.TaskProgressBeanObjectStatus(p.Status),
			Progress: percent, Submitted: p.created.UnixMilli(), LastUpdate: p.updated.UnixMilli(),
			ElapsedRuntime: p.updated.Sub(p.created).Milliseconds(), Result: p.BulkJob,
		}
		if p.finished != nil {
			result.Finished = new(p.finished.UnixMilli())
		}
		httpapi.JSON(w, 200, result)
	} else {
		httpapi.JSON(w, 200, api.BulkOperationProgress{
			TaskId: &p.Id, Created: new(p.created.UTC()), Updated: new(p.updated.UTC()), Status: new(api.BulkOperationProgressStatus(p.Status)),
			ProgressPercent: &percent, TotalIssueCount: new(int32(total)), InvalidOrInaccessibleIssueCount: &p.hidden,
			FailedAccessibleIssues: &p.failures, ProcessedAccessibleIssues: &p.processed,
		})
	}
	return nil
}
