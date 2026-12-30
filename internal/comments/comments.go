// Package comments stores the comments on issues and answers their operations.
package comments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
)

// Service answers the comment operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
}

// Routes adds the comment operations, apart from Get.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /rest/api/3/comment/list", s.Auth.Require(s.byIDs))
	const all = "/rest/api/3/issue/{issueIdOrKey}/comment"
	mux.HandleFunc("GET "+all, s.Auth.Require(s.page))
	mux.HandleFunc("POST "+all, s.Auth.Require(s.add))
	mux.HandleFunc("PUT "+all+"/{id}", s.Auth.Require(s.edit))
	mux.HandleFunc("DELETE "+all+"/{id}", s.Auth.Require(s.remove))
	mux.HandleFunc("GET /rest/gidora/1/issue/{issueIdOrKey}/comment-visibility", s.Auth.Require(s.choices))
}

type comment struct {
	id, issueID int64
	author      string
	body        json.RawMessage
	created     time.Time
	edited      *time.Time // nil if it never was
	visibility  issues.Visibility
	rule        int64 // that wrote it, or 0
}

// querier is a database pool or a transaction.
type querier = metadata.Querier

// Both single and bulk reads start with the same visibility checks.
var visible = ` FROM comments c JOIN issues i ON i.id = c.issue_id LEFT JOIN roles r ON r.id = c.role_id LEFT JOIN groups g ON g.id = c.group_id
	WHERE ` + access.VisibleIssue("i", "$1") + ` AND ` + access.VisibleComment("c", "i", "$1")
var from = visible + ` AND c.issue_id = $2`

// list returns comments that viewer can see. rest continues the WHERE clause,
// and its own arguments start at $3.
func list(ctx context.Context, db querier, viewer auth.User, issueID int64, rest string, args ...any) ([]comment, error) {
	return selectComments(ctx, db, from+rest, append([]any{viewer.AccountID, issueID}, args...)...)
}

func (s *Service) byIDs(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.IssueCommentListRequestBean](w, r)
	if err != nil {
		return err
	}
	if len(in.Ids) == 0 || len(in.Ids) > 1000 {
		return httpapi.Fail(400, "Send 1 to 1000 comment IDs.")
	}
	found, err := selectComments(r.Context(), s.DB, visible+" AND c.id=ANY($2) ORDER BY c.id", u.AccountID, in.Ids)
	if err != nil {
		return err
	}
	values, err := s.write(r, u, found...)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, map[string]any{"values": values, "total": len(values), "isLast": true, "startAt": 0, "maxResults": 1000})
	return nil
}

func selectComments(ctx context.Context, db querier, clause string, args ...any) ([]comment, error) {
	rows, err := db.Query(ctx, `SELECT c.id, c.issue_id, c.author_account_id, c.body, c.created_at, c.edited_at,
			coalesce(c.visibility, ''), coalesce(r.name, g.name, ''), coalesce(r.name, g.id::text), coalesce(c.rule_id, 0)`+clause, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c comment, err error) {
		err = row.Scan(&c.id, &c.issueID, &c.author, &c.body, &c.created, &c.edited, &c.visibility.Type, &c.visibility.Value, &c.visibility.Identifier, &c.rule)
		return c, err
	})
}

var notFound = httpapi.Fail(http.StatusNotFound, "The comment was not found.")

// find returns the comment of this issue that r names.
func find(r *http.Request, db querier, viewer auth.User, issueID int64) (comment, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return comment{}, notFound
	}
	return byID(r.Context(), db, viewer, issueID, id)
}

// byID says the same of a comment that viewer can't see as of none.
func byID(ctx context.Context, db querier, viewer auth.User, issueID, id int64) (comment, error) {
	found, err := list(ctx, db, viewer, issueID, " AND c.id = $3", id)
	if err != nil {
		return comment{}, err
	}
	if len(found) == 0 {
		return comment{}, notFound
	}
	return found[0], nil
}

// write returns comments in the API's format.
func (s *Service) write(r *http.Request, viewer auth.User, found ...comment) ([]map[string]any, error) {
	return write(r.Context(), s.DB, s.Auth.Origin(r), viewer, found...)
}

// Read returns a comment in the API's format, or nil if viewer can't see it.
func Read(r *http.Request, db querier, origin string, viewer auth.User, issueID, id int64) (map[string]any, error) {
	found, err := list(r.Context(), db, viewer, issueID, " AND c.id = $3", id)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	out, err := write(r.Context(), db, origin, viewer, found...)
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

// Field returns the "comment" field of each of these issues for viewer. It holds
// every comment that viewer can see, oldest first.
func (s *Service) Field(r *http.Request, db querier, viewer auth.User, issueIDs []int64) (map[int64]map[string]any, error) {
	out := make(map[int64]map[string]any, len(issueIDs))
	for _, id := range issueIDs {
		out[id] = map[string]any{"startAt": 0, "maxResults": 0, "total": 0, "comments": []map[string]any{}}
	}
	if len(issueIDs) == 0 {
		return out, nil
	}
	found, err := selectComments(r.Context(), db, visible+" AND c.issue_id=ANY($2) ORDER BY c.issue_id, c.id", viewer.AccountID, issueIDs)
	if err != nil || len(found) == 0 {
		return out, err
	}
	values, err := write(r.Context(), db, s.Auth.Origin(r), viewer, found...)
	if err != nil {
		return nil, err
	}
	for n, c := range found {
		page := out[c.issueID]
		list := append(page["comments"].([]map[string]any), values[n])
		page["comments"] = list
		page["total"] = len(list)
		page["maxResults"] = len(list)
	}
	return out, nil
}

func write(ctx context.Context, db querier, origin string, viewer auth.User, found ...comment) ([]map[string]any, error) {
	ids, rules := make([]string, len(found)), make([]int64, len(found))
	for n, c := range found {
		ids[n], rules[n] = c.author, c.rule
	}
	people, err := auth.ReadUsers(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	marks, err := issues.RuleMarks(ctx, db, viewer, rules)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(found))
	for n, c := range found {
		// Only the author can edit a comment, so they are its last editor too.
		author, updated := people[c.author].API(origin, viewer), c.created
		if c.edited != nil {
			updated = *c.edited
		}
		out[n] = map[string]any{
			"self": fmt.Sprintf("%s/rest/api/3/issue/%d/comment/%d", origin, c.issueID, c.id), "id": strconv.FormatInt(c.id, 10),
			"author": author, "updateAuthor": author, "body": c.body,
			"created": c.created.UTC().Format(issues.TimeFormat), "updated": updated.UTC().Format(issues.TimeFormat),
		}
		if !c.visibility.Everyone() {
			out[n]["visibility"] = c.visibility
		}
		if c.rule != 0 {
			out[n]["automation"] = marks[c.rule]
		}
	}
	return out, nil
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, u auth.User, status int, c comment) error {
	out, err := s.write(r, u, c)
	if err != nil {
		return err
	}
	httpapi.JSON(w, status, out[0])
	return nil
}

// By ID is by creation too: comments are numbered while their issue is locked.
var orders = map[string]string{"": "c.id", "created": "c.id", "-created": "c.id DESC"}

func (s *Service) page(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 100, 100)
	if err != nil {
		return err
	}
	// An unescaped + in an address arrives as a space.
	order, ok := orders[strings.TrimLeft(q.Get("orderBy"), "+ ")]
	if !ok {
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be created, +created or -created.")
	}
	issue, err := issues.Find(r, s.DB, u)
	if err != nil {
		return err
	}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from, u.AccountID, issue.ID).Scan(&total); err != nil {
		return err
	}
	found, err := list(r.Context(), s.DB, u, issue.ID, " ORDER BY "+order+" LIMIT $3 OFFSET $4", maxResults, startAt)
	if err != nil {
		return err
	}
	comments, err := s.write(r, u, found...)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"startAt": startAt, "maxResults": maxResults, "total": total, "comments": comments})
	return nil
}

// Get answers with one comment. The server routes to it, see issueParts.
func (s *Service) Get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	issue, err := issues.Find(r, s.DB, u)
	if err != nil {
		return err
	}
	c, err := find(r, s.DB, u, issue.ID)
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusOK, c)
}

// choices lists what the viewer can limit a comment on this issue to.
func (s *Service) choices(w http.ResponseWriter, r *http.Request, u auth.User) error {
	issue, err := issues.Find(r, s.DB, u)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT type, name, identifier FROM (
			SELECT 'role' AS type, r.name, r.name AS identifier FROM roles r
			WHERE r.id IN (SELECT m.role_id FROM project_roles m WHERE m.project_id = $2 AND m.account_id = $1) AND $2 IN (SELECT visible_projects($1))
			UNION ALL
			SELECT 'group', g.name, g.id::text FROM groups g WHERE g.id IN (SELECT p.group_id FROM group_people p WHERE p.account_id = $1)
		) choices ORDER BY type DESC, lower(name)`, u.AccountID, issue.ProjectID)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v issues.Visibility, err error) {
		return v, row.Scan(&v.Type, &v.Value, &v.Identifier)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, append([]issues.Visibility{}, out...))
	return nil
}

// read returns the comment in the request.
func read(w http.ResponseWriter, r *http.Request) (issues.NewComment, error) {
	in, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return issues.NewComment{}, err
	}
	c, errs := issues.ReadComment(in)
	if len(errs) > 0 {
		return c, httpapi.Invalid(errs)
	}
	return c, nil
}

// beginner is a database pool, or a transaction that this becomes a part of.
type beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

// change runs do in a transaction with the issue locked, and those of groups
// that the viewer is in. If do says that everyone who can see the issue can
// notice the change, the issue counts as updated. A new time without anything
// to see would give a limited comment away.
func change(r *http.Request, db beginner, u auth.User, need access.Permission, groups []string, do func(tx pgx.Tx, issue issues.Ref) (open bool, err error)) error {
	return pgx.BeginFunc(r.Context(), db, func(tx pgx.Tx) error {
		issue, err := issues.FindToChange(r, tx, u, need, groups...)
		if err != nil {
			return err
		}
		open, err := do(tx, issue)
		if err != nil || !open {
			return err
		}
		_, err = tx.Exec(r.Context(), `UPDATE issues SET updated_at = clock_timestamp()
			WHERE id = $1 AND `+access.VisibleIssue("issues", "$2"), issue.ID, u.AccountID)
		return err
	})
}

func (s *Service) add(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := read(w, r)
	if err != nil {
		return err
	}
	c, err := add(r, s.DB, u, in)
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusCreated, c)
}

// AddIn adds a comment of u to the issue that r names, as a part of tx.
func AddIn(r *http.Request, tx pgx.Tx, u auth.User, in issues.NewComment) error {
	_, err := add(r, tx, u, in)
	return err
}

func add(r *http.Request, db beginner, u auth.User, in issues.NewComment) (c comment, err error) {
	err = change(r, db, u, access.AddComments, in.Visibility.Groups(), func(tx pgx.Tx, issue issues.Ref) (bool, error) {
		ctx := r.Context()
		limits, err := in.Visibility.Limits(ctx, tx, u, issue.ProjectID, "visibility")
		if err != nil {
			return false, err
		}
		if err := issues.CheckPictures(ctx, tx, u, issue.ID, "body", in.Body, nil); err != nil {
			return false, err
		}
		id, err := issues.AddComment(ctx, tx, u, issue.ID, in.Body, limits)
		if err != nil {
			return false, err
		}
		if c, err = byID(ctx, tx, u, issue.ID, id); err != nil {
			return false, err
		}
		mentioned := issues.Mentioned(in.Body, nil)
		watching := mentioned
		if events.Rule(ctx) == 0 { // or they would soon watch the whole project
			watching = append(watching, u.AccountID)
		}
		if err := issues.AutoWatch(ctx, tx, u, issue.ID, id, watching...); err != nil {
			return false, err
		}
		return c.visibility.Everyone(), notifications.Send(ctx, tx, u.AccountID, issue.ID, notifications.Event{CommentID: id, InComment: mentioned})
	})
	return c, err
}

func (s *Service) edit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := read(w, r)
	if err != nil {
		return err
	}
	var c comment
	err = change(r, s.DB, u, access.EditOwnComments, in.Visibility.Groups(), func(tx pgx.Tx, issue issues.Ref) (bool, error) {
		ctx := r.Context()
		before, err := find(r, tx, u, issue.ID)
		if err != nil {
			return false, err
		}
		if before.author != u.AccountID {
			return false, httpapi.Fail(http.StatusForbidden, "Only its author can edit a comment.")
		}
		if err := issues.CheckPictures(ctx, tx, u, issue.ID, "body", in.Body, before.body); err != nil {
			return false, err
		}
		// Authors can keep a role or group that they have left.
		if in.Visibility != nil && !issues.SameVisibility(*in.Visibility, before.visibility) {
			limits, err := in.Visibility.Limits(ctx, tx, u, issue.ProjectID, "visibility")
			if err != nil {
				return false, err
			}
			if err := notifications.Forget(ctx, tx, u.AccountID, before.id); err != nil {
				return false, err
			}
			if err := issues.LimitComment(ctx, tx, u, before.id, limits); err != nil {
				return false, err
			}
			if err := notifications.Forget(ctx, tx, u.AccountID, before.id); err != nil {
				return false, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE comments c SET body = $2, edited_at = clock_timestamp()
			FROM issues i WHERE c.id = $1 AND i.id = c.issue_id AND `+access.VisibleIssue("i", "$3")+` AND `+access.VisibleComment("c", "i", "$3"),
			before.id, in.Body, u.AccountID); err != nil {
			return false, err
		}
		if c, err = byID(ctx, tx, u, issue.ID, before.id); err != nil {
			return false, err
		}
		if err := events.Queue(ctx, tx, events.Event{Kind: events.CommentUpdated, Actor: u.AccountID, Issue: issue.ID, Comment: c.id}); err != nil {
			return false, err
		}
		open := before.visibility.Everyone() || c.visibility.Everyone()
		mentioned := issues.Mentioned(in.Body, before.body)
		if len(mentioned) > 0 {
			if err := issues.AutoWatch(ctx, tx, u, issue.ID, c.id, mentioned...); err != nil {
				return false, err
			}
		}
		return open, notifications.Send(ctx, tx, u.AccountID, issue.ID, notifications.Event{CommentID: c.id, InComment: mentioned, Edited: true})
	})
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusOK, c)
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	// The group that lets them see it must be locked before the issue.
	issue, err := issues.Find(r, s.DB, u)
	if err != nil {
		return err
	}
	seen, err := find(r, s.DB, u, issue.ID)
	if err != nil {
		return err
	}
	err = change(r, s.DB, u, access.BrowseProjects, seen.visibility.Groups(), func(tx pgx.Tx, issue issues.Ref) (bool, error) {
		c, err := find(r, tx, u, issue.ID)
		if err != nil {
			return false, err
		}
		if !issue.Grants.Can(access.DeleteAllComments) && (u.AccountID != c.author || !issue.Grants.Can(access.DeleteOwnComments)) {
			return false, access.Forbidden
		}
		outside := u
		outside.Outside = true
		body, err := Read(r, tx, s.Auth.Origin(r), outside, issue.ID, c.id)
		if err != nil {
			return false, err
		}
		if err := events.Queue(r.Context(), tx, events.Event{Kind: events.CommentDeleted, Actor: u.AccountID, Issue: issue.ID, Comment: c.id, Body: body}); err != nil {
			return false, err
		}
		_, err = tx.Exec(r.Context(), `DELETE FROM comments c USING issues i WHERE c.id = $1 AND c.issue_id = $2 AND i.id = c.issue_id AND i.project_id = $3
			AND `+access.VisibleIssue("i", "$4")+` AND `+access.VisibleComment("c", "i", "$4"), c.id, issue.ID, issue.ProjectID, u.AccountID)
		return c.visibility.Everyone(), err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
