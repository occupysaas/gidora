package issues

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// This file is the only place that sets a parent, and it keeps the levels right:
// an epic has no parent, a sub-task has a standard issue, and a standard issue can
// have an epic. All are in one project, whose lock keeps them as they are.
//
// A parent or child that the viewer can't see is left out of every answer. It
// never makes a request fail either, because the refusal would tell of it.

// Follows is SQL that says whether an issue is a sub-task with a parent. The
// database keeps those in the sprint, the backlog or on the board with the parent,
// so lists for planning and their sums leave them out.
func Follows(alias string) string {
	return fmt.Sprintf("(%[1]s.parent_id IS NOT NULL AND %[1]s.type_id IN (SELECT id FROM issue_types WHERE level = -1))", alias)
}

func (i issue) follows() bool { return i.parent != nil && i.kind.Level == metadata.SubtaskLevel }

// parentsOf returns the parents that viewer can see, by ID.
func parentsOf(ctx context.Context, db metadata.Querier, viewer auth.User, found []issue) (map[int64]issue, error) {
	var ids []int64
	for _, i := range found {
		if i.parent != nil {
			ids = append(ids, *i.parent)
		}
	}
	out := map[int64]issue{}
	if len(ids) == 0 {
		return out, nil
	}
	parents, err := List(ctx, db, viewer, "AND i.id = ANY($2)", ids)
	for _, p := range parents {
		out[p.id] = p
	}
	return out, err
}

// subtasksOf returns the sub-tasks that viewer can see, by the ID of their parent.
func subtasksOf(ctx context.Context, db metadata.Querier, viewer auth.User, found []issue) (map[int64][]issue, error) {
	var ids []int64
	for _, i := range found {
		if i.kind.Level == metadata.StandardLevel {
			ids = append(ids, i.id)
		}
	}
	out := map[int64][]issue{}
	if len(ids) == 0 {
		return out, nil
	}
	children, err := List(ctx, db, viewer, "AND i.parent_id = ANY($2) ORDER BY i.rank, i.id", ids)
	for _, c := range children {
		out[*c.parent] = append(out[*c.parent], c)
	}
	return out, err
}

const badParent = "Choose a parent by its ID or key."

// takeParent removes the parent from in and returns its ID or key. Nil means that
// the request has none, and empty text that the issue should have none.
func (in *input) takeParent() (*string, error) {
	raw, sent := in.Fields["parent"]
	if operations, updated := in.Update["parent"]; updated {
		if sent {
			return nil, httpapi.Invalid(map[string]string{"parent": "Change a field in fields or in update, not in both."})
		}
		if len(operations) != 1 || len(operations[0]) != 1 || operations[0]["set"] == nil {
			return nil, httpapi.Invalid(map[string]string{"parent": "Use one set operation."})
		}
		raw, sent = operations[0]["set"], true
	}
	if !sent {
		return nil, nil
	}
	delete(in.Fields, "parent")
	delete(in.Update, "parent")
	name := readIssueName(raw)
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || name == "" && len(value) > 0 && string(value["none"]) != "true" {
		return nil, httpapi.Invalid(map[string]string{"parent": badParent})
	}
	return &name, nil
}

// settleParent gives i the parent that a request names, if it names one, and
// drops what no longer fits a new type. It returns the entries for the history.
// The project must be locked.
func (i *issue) settleParent(ctx context.Context, tx pgx.Tx, u auth.User, before issue, name *string) ([]Change, error) {
	moved := before.id != 0 && i.kind.Level != before.kind.Level
	if name == nil && !moved && before.id != 0 {
		return nil, nil
	}
	if moved {
		if err := before.freeChildren(ctx, tx, u); err != nil {
			return nil, err
		}
		i.parent = nil
	}
	if name != nil {
		i.parent = nil
	}
	if name != nil && *name != "" {
		parent, err := findNamed(ctx, tx, u, *name)
		if errors.Is(err, errNotFound) {
			return nil, httpapi.Invalid(map[string]string{"parent": errNotFound.Message})
		}
		if err != nil {
			return nil, err
		}
		if parent.archived.at != nil {
			return nil, httpapi.Invalid(map[string]string{"parent": "This issue is archived. Bring it back first."})
		}
		if message := i.wrongParent(parent); message != "" {
			return nil, httpapi.Invalid(map[string]string{"parent": message})
		}
		i.parent = &parent.id
	}
	if i.kind.Level == metadata.SubtaskLevel && i.parent == nil {
		return nil, httpapi.Invalid(map[string]string{"parent": "A sub-task needs a parent."})
	}
	return parentChanges(ctx, tx, u, before.parent, i.parent)
}

func (i issue) wrongParent(parent issue) string {
	switch {
	case i.kind.Level == metadata.EpicLevel:
		return "An epic can't have a parent."
	case parent.id == i.id:
		return "An issue can't be its own parent."
	case parent.projectID != i.projectID:
		return "Choose a parent in the same project."
	case parent.kind.Level == i.kind.Level+1:
		return ""
	case i.kind.Level == metadata.SubtaskLevel:
		return "The parent of a sub-task can't be an epic or another sub-task."
	}
	return "Choose an epic as the parent."
}

// freeChildren refuses a new level for an issue with children. Those that u can't
// see lose their parent instead.
func (i issue) freeChildren(ctx context.Context, tx pgx.Tx, u auth.User) error {
	seen, err := List(ctx, tx, u, "AND i.parent_id = $2", i.id)
	if err != nil {
		return err
	}
	if len(seen) > 0 {
		return &httpapi.Error{Status: http.StatusBadRequest, Fields: map[string]string{
			"issuetype": fmt.Sprintf("Issues below this one: %d. First give them another parent or type.", len(seen))}}
	}
	return i.releaseChildren(ctx, tx, u)
}

// releaseChildren takes the parent from all issues below, also hidden ones.
func (i issue) releaseChildren(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if err := access.Upkeep(ctx, tx); err != nil { // some can be archived
		return err
	}
	rows, err := tx.Query(ctx, `UPDATE issues i SET parent_id = NULL, updated_at = clock_timestamp()
		WHERE i.parent_id = $1 AND i.project_id IN (SELECT visible_projects($2)) RETURNING i.id`, i.id, u.AccountID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		return err
	}
	changes, err := parentChanges(ctx, tx, u, &i.id, nil)
	if err != nil {
		return err
	}
	_, err = RecordAll(ctx, tx, ids, u, changes...)
	return err
}

// parentChanges returns one entry for the old parent and one for the new, so that
// each is hidden from those who can't see the issue that it names.
func parentChanges(ctx context.Context, tx pgx.Tx, u auth.User, from, to *int64) ([]Change, error) {
	if from == to || from != nil && to != nil && *from == *to {
		return nil, nil
	}
	var changes []Change
	for _, id := range []*int64{from, to} {
		if id == nil {
			continue
		}
		var key string
		// The old one can be hidden from u, but not from everyone who reads the entry.
		if err := tx.QueryRow(ctx, `SELECT p.key || '-' || i.number FROM issues i JOIN projects p ON p.id = i.project_id
			WHERE i.id = $1 AND p.id IN (SELECT visible_projects($2))`, *id, u.AccountID).Scan(&key); err != nil {
			return nil, err
		}
		c := Change{Field: "parent", Linked: *id}
		if id == from {
			c.From, c.FromText = strconv.FormatInt(*id, 10), key
		} else {
			c.To, c.ToText = strconv.FormatInt(*id, 10), key
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// joinFamily ranks a sub-task after its parent and the sub-tasks that are there.
func (i issue) joinFamily(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if !i.follows() {
		return nil
	}
	_, end, err := familyRanks(ctx, tx, u, *i.parent, i.id)
	if err != nil {
		return err
	}
	return insert(ctx, tx, u, issue{projectID: i.projectID, rank: end}, true, []int64{i.id})
}

// familyRanks returns the first and last rank of an issue and its sub-tasks, without
// one of them.
func familyRanks(ctx context.Context, tx pgx.Tx, u auth.User, id, without int64) (first, last int64, err error) {
	err = tx.QueryRow(ctx, `SELECT min(i.rank), max(i.rank) FROM issues i WHERE (i.id = $1 OR i.parent_id = $1 AND `+Follows("i")+`)
		AND i.id <> $3 AND i.project_id IN (SELECT visible_projects($2))`, id, u.AccountID, without).Scan(&first, &last)
	return first, last, err
}

// families adds the sub-tasks of each issue after it, because they move along.
func families(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT i.id FROM unnest($1::bigint[]) WITH ORDINALITY AS m(id, n)
		JOIN issues i ON i.id = m.id OR i.parent_id = m.id AND `+Follows("i")+`
		WHERE i.project_id IN (SELECT visible_projects($2)) ORDER BY m.n, i.id <> m.id, i.rank, i.id`, ids, u.AccountID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// deleteSubtasks deletes the sub-tasks of i that u can see if u agreed to that. The
// others stay and lose their parent.
func (s *Service) deleteSubtasks(r *http.Request, tx pgx.Tx, u auth.User, i issue) error {
	all, err := subtasksOf(r.Context(), tx, u, []issue{i})
	if err != nil {
		return err
	}
	subtasks := all[i.id]
	if len(subtasks) > 0 && r.URL.Query().Get("deleteSubtasks") != "true" {
		n := strconv.Itoa(len(subtasks))
		return &httpapi.Error{Status: http.StatusBadRequest, Fields: map[string]string{"subtasks": n},
			Message: "Sub-tasks of this issue: " + n + ". To delete them too, send deleteSubtasks=true."}
	}
	for _, sub := range subtasks {
		if _, err := access.RequireOnIssue(r.Context(), tx, u.AccountID, sub.projectID, sub.id, access.DeleteIssues); err != nil {
			return err
		}
		if err := s.delete(r, tx, u, sub.id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) delete(r *http.Request, tx pgx.Tx, u auth.User, id int64) error {
	if s.Deleting != nil {
		if err := s.Deleting(r, tx, u, id); err != nil {
			return err
		}
	}
	_, err := tx.Exec(r.Context(), "DELETE FROM issues WHERE id = $1 AND "+access.VisibleIssue("issues", "$2"), id, u.AccountID)
	return err
}

// Epic is an epic in the format of the operations for boards. It is done when its
// status is.
type Epic struct {
	ID, ProjectID int64
	Summary       string
	Done          bool
}

// API returns the epic in the API's format.
func (e Epic) API(origin string) map[string]any {
	return map[string]any{"id": e.ID, "self": fmt.Sprintf("%s/rest/agile/1.0/epic/%d", origin, e.ID), "name": e.Summary, "summary": e.Summary, "done": e.Done}
}

// Epics returns the epics of a project that viewer can see, by rank, and how many
// there are. done limits them to those that are finished or aren't.
func Epics(ctx context.Context, db metadata.Querier, viewer auth.User, project int64, done *bool, startAt int64, size int32) ([]Epic, int64, error) {
	from := ` FROM issues i JOIN statuses st ON st.id = i.status_id JOIN issue_types t ON t.id = i.type_id
		WHERE i.project_id = $2 AND t.level = 1 AND ($3::boolean IS NULL OR (st.category = 'done') = $3) AND ` + access.InProject("i") + ` AND ` + access.VisibleIssue("i", "$1")
	rows, err := db.Query(ctx, "SELECT count(*)"+from, viewer.AccountID, project, done)
	if err != nil {
		return nil, 0, err
	}
	total, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, 0, err
	}
	rows, err = db.Query(ctx, "SELECT i.id, i.project_id, i.summary, st.category = 'done'"+from+
		" ORDER BY i.rank, i.id LIMIT $4 OFFSET $5", viewer.AccountID, project, done, size, startAt)
	if err != nil {
		return nil, 0, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Epic])
	return all, total, err
}

var errNoEpic = httpapi.Fail(http.StatusNotFound, "The epic was not found.")

// FindEpic returns the epic with this ID or key, if viewer can see it.
func FindEpic(ctx context.Context, db metadata.Querier, viewer auth.User, idOrKey string) (Epic, error) {
	i, err := findNamed(ctx, db, viewer, idOrKey)
	if errors.Is(err, errNotFound) || err == nil && i.kind.Level != metadata.EpicLevel {
		err = errNoEpic
	}
	return Epic{i.id, i.projectID, i.summary, i.status.Category == metadata.Finished}, err
}

// SetEpic moves 1 to 50 issues of one project to an epic, or takes theirs away if
// epic is empty.
func (s *Service) SetEpic(w http.ResponseWriter, r *http.Request, u auth.User, epic string) error {
	in, err := httpapi.Read[struct {
		Issues []string `json:"issues"`
	}](w, r)
	if err != nil {
		return err
	}
	if len(in.Issues) == 0 || len(in.Issues) > 50 {
		return httpapi.Invalid(map[string]string{"issues": "Send 1 to 50 IDs or keys of issues."})
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var project int64
		if epic != "" {
			e, err := FindEpic(ctx, tx, u, epic)
			if err != nil {
				return err
			}
			// Published: whoever moves issues to an epic can edit the epic too.
			if _, err := access.RequireOnIssue(ctx, tx, u.AccountID, e.ProjectID, e.ID, access.EditIssues); err != nil {
				return err
			}
			// It can have changed before the lock.
			if e, err = FindEpic(ctx, tx, u, strconv.FormatInt(e.ID, 10)); err != nil {
				return err
			}
			project, epic = e.ProjectID, strconv.FormatInt(e.ID, 10)
		}
		var done []int64
		for _, name := range in.Issues {
			i, err := findNamed(ctx, tx, u, name)
			if err != nil {
				return err
			}
			if project == 0 {
				project = i.projectID
			}
			if i.projectID != project || slices.Contains(done, i.id) {
				return httpapi.Invalid(map[string]string{"issues": "Choose distinct issues in the same project."})
			}
			done = append(done, i.id)
			if _, err := access.RequireOnIssue(ctx, tx, u.AccountID, project, i.id, access.EditIssues); err != nil {
				return err
			}
			before, err := findNamed(ctx, tx, u, strconv.FormatInt(i.id, 10))
			if err != nil {
				return err
			}
			if before.kind.Level != metadata.StandardLevel {
				return httpapi.Invalid(map[string]string{"issues": "Only issues that are neither epics nor sub-tasks can have an epic."})
			}
			i = before
			changes, err := i.settleParent(ctx, tx, u, before, &epic)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, "UPDATE issues SET parent_id = $3, updated_at = clock_timestamp() WHERE id = $1 AND "+access.VisibleIssue("issues", "$2"),
				i.id, u.AccountID, i.parent); err != nil {
				return err
			}
			if _, err := Record(ctx, tx, i.id, u, changes...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
