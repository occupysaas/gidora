// Package notifications delivers issue changes to each person's inbox.
package notifications

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// Event describes only what changed. An assignment on creation has no ChangeID.
type Event struct {
	// The new assignee, or that nobody is one any more.
	Assignee   string
	Unassigned bool
	// Resolved and Reopened say more about a new status.
	Status, Resolved, Reopened     bool
	Created, Updated               bool
	ChangeID, CommentID, WorklogID int64
	// The accounts and groups that the description or a long text field, and the
	// comment, didn't mention before, by ID.
	// Edited says that the comment isn't new.
	Mentioned, InComment []string
	Edited               bool
}

const cutoff = "statement_timestamp() - interval '90 days'"

// Send runs after automatic watching, with the issue saved and still locked. The
// scheme of the project says who hears of a change, and everyone's own choices
// and access can only take away from that. Mentions don't depend on the scheme.
func Send(ctx context.Context, tx pgx.Tx, actor string, issueID int64, e Event) error {
	var about, ranks []int64
	var kinds, whats []string
	for _, n := range e.news() {
		about, ranks = append(about, n.event), append(ranks, int64(n.rank))
		kinds, whats = append(kinds, n.kind), append(whats, n.what)
	}
	if len(about)+len(e.Mentioned)+len(e.InComment) == 0 {
		return nil
	}
	candidates := `
		-- Each person hears about the first of these events that they didn't turn off.
		SELECT DISTINCT ON (u.account_id) u.account_id, i.id, candidates.kind, $1,
			CASE WHEN candidates.kind <> 'comment' THEN NULLIF($4::bigint, 0) END, CASE WHEN candidates.about = 'comment' THEN NULLIF($5::bigint, 0) END,
			CASE WHEN candidates.about = 'work' THEN NULLIF($8::bigint, 0) END, NULLIF(candidates.what, '')
		FROM issues i
		CROSS JOIN LATERAL (
			SELECT 2 AS rank, 'mention' AS kind, unnest($7::text[]) AS account_id, 'comment' AS about, '' AS what
			UNION ALL
			` + throughGroups(2, "$7", "$5") + `
			UNION ALL
			SELECT 3, 'mention', unnest($6::text[]), '', ''
			UNION ALL
			` + throughGroups(3, "$6", "") + `
			UNION ALL
			` + throughScheme("$9", "$10", "$11", "$12", "$3") + `
		) candidates
		JOIN users u USING (account_id)
		WHERE i.id = $2 AND i.project_id IN (SELECT visible_projects($1))
			AND u.active AND NOT u.program AND u.account_id <> $1 AND ` + access.VisibleIssue("i", "u.account_id") + `
			AND (candidates.about <> 'comment' OR EXISTS (SELECT 1 FROM comments c WHERE c.id = $5 AND ` + access.VisibleComment("c", "i", "u.account_id") + `))
			AND (candidates.about <> 'work' OR EXISTS (SELECT 1 FROM worklogs w WHERE w.id = $8 AND ` + access.VisibleComment("w", "i", "u.account_id") + `))
			AND ` + choice("u.account_id", "i.project_id", "candidates.kind") + ` <> 'none'
		ORDER BY u.account_id, candidates.rank`
	args := []any{actor, issueID, e.Assignee, e.ChangeID, e.CommentID, e.Mentioned, e.InComment, e.WorklogID, about, ranks, kinds, whats}
	if job, bulk := events.BulkJob(ctx); bulk {
		if job == 0 {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO bulk_recipients(job,recipient,issue_id,kind,change_id)
			SELECT $13,recipient,issue_id,kind,change_id FROM (`+candidates+`) AS picked(recipient,issue_id,kind,actor,change_id,comment_id,worklog_id,event)`, append(args, job)...)
		return err
	}
	rows, err := tx.Query(ctx, `INSERT INTO notifications (recipient, issue_id, kind, actor, change_id, comment_id, worklog_id, event)
		`+candidates+`
		-- Someone who heard about the comment is told once if an edit mentions them.
		ON CONFLICT (comment_id, recipient) WHERE comment_id IS NOT NULL AND kind <> 'update' DO UPDATE
			SET kind = 'mention', created_at = excluded.created_at, read_at = NULL,
				email_at = excluded.email_at, email_attempts = 0, email_held_until = NULL
			WHERE notifications.kind <> 'mention'
		RETURNING id, recipient`,
		args...)
	if err != nil {
		return err
	}
	return finish(ctx, tx, actor, rows)
}

func finish(ctx context.Context, tx pgx.Tx, actor string, rows pgx.Rows) error {
	var ids []int64
	var recipients []string
	var id int64
	var recipient string
	if _, err := pgx.ForEachRow(rows, []any{&id, &recipient}, func() error {
		ids, recipients = append(ids, id), append(recipients, recipient)
		return nil
	}); err != nil || len(ids) == 0 {
		return err
	}
	if err := queueAlerts(ctx, tx, ids, recipients); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM notifications WHERE id IN (
		SELECT n.id FROM notifications n JOIN issues i ON i.id = n.issue_id
		WHERE n.created_at < `+cutoff+` AND `+access.VisibleIssue("i", "$1")+`
		ORDER BY n.created_at LIMIT 100 FOR UPDATE OF n SKIP LOCKED)`, actor)
	return err
}

// Forget deletes the messages, and the emails that wait, about a comment for
// everyone who can't see it. Run it before and after a change of who can: then
// nobody gets old messages as news when they can see the comment again.
func Forget(ctx context.Context, tx pgx.Tx, actor string, commentID int64) error {
	_, err := tx.Exec(ctx, `DELETE FROM notifications n USING comments c, issues i
		WHERE n.comment_id = $1 AND c.id = n.comment_id AND i.id = c.issue_id AND `+access.VisibleIssue("i", "$2")+`
			AND NOT `+access.VisibleComment("c", "i", "n.recipient"), commentID, actor)
	return err
}

// ForgetWork does the same for an entry of work, also after its deletion. Run it
// after the change.
func ForgetWork(ctx context.Context, tx pgx.Tx, actor string, worklogID int64) error {
	_, err := tx.Exec(ctx, `DELETE FROM notifications n USING worklogs w, issues i
		WHERE n.worklog_id = $1 AND w.id = n.worklog_id AND i.id = w.issue_id AND `+access.VisibleIssue("i", "$2")+`
			AND (w.deleted OR NOT `+access.VisibleComment("w", "i", "n.recipient")+`)`, worklogID, actor)
	return err
}

type service struct{ *auth.Service }

// Routes adds the operations. Without live, pages have to ask from time to time.
func Routes(mux *http.ServeMux, accounts *auth.Service, live *Live) {
	s := service{accounts}
	const path = "/rest/gidora/1/notifications"
	mux.HandleFunc("GET "+path, accounts.Require(s.list))
	mux.HandleFunc("GET "+path+"/count", accounts.Require(s.count))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.setRead))
	mux.HandleFunc("POST "+path+"/read", accounts.Require(s.readThrough))
	if live == nil {
		live = &Live{}
	}
	mux.HandleFunc("GET /rest/gidora/1/news", accounts.RequireSession(live.stream))
	s.emailRoutes(mux)
	s.settingsRoutes(mux)
	s.scheduleRoutes(mux)
	s.deviceRoutes(mux)
}

// visible is SQL for the notifications n that account $1 can see. The subquery
// makes PostgreSQL check them one by one, so that a page or a count can stop
// early. With a join it checks them all first.
var visible = `n.recipient = $1 AND n.created_at >= ` + cutoff + ` AND (SELECT true FROM issues i WHERE i.id = n.issue_id
	AND ` + access.VisibleIssue("i", "$1") + `
	AND (n.comment_id IS NULL OR EXISTS (SELECT 1 FROM comments c WHERE c.id = n.comment_id AND ` + access.VisibleComment("c", "i", "$1") + `))
	AND ` + seesWork("$1") + `)`

// updated is SQL for what an update was. A summary of many changes doesn't say.
const updated = `CASE WHEN n.kind = 'update' THEN coalesce(n.event, 'updated') END`

type item struct {
	RuleName      *string         `json:"ruleName,omitempty"`
	ProjectKey    *string         `json:"projectKey,omitempty"`
	Message       *string         `json:"message,omitempty"`
	BulkIDs       []string        `json:"bulkIds,omitempty"`
	SecurityLevel *string         `json:"securityLevel,omitempty"`
	ID            string          `json:"id"`
	IssueKey      string          `json:"issueKey"`
	Summary       string          `json:"summary"`
	Kind          string          `json:"kind"`
	Event         *string         `json:"event,omitempty"`
	Actor         api.UserDetails `json:"actor"`
	Created       time.Time       `json:"created"`
	Read          bool            `json:"read"`
	FromStatus    *string         `json:"fromStatus,omitempty"`
	ToStatus      *string         `json:"toStatus,omitempty"`
	CommentID     *string         `json:"commentId,omitempty"`
}

func positive(value string) (int64, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func (s service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q, err := url.ParseQuery(r.URL.RawQuery)
	bad := httpapi.Fail(http.StatusBadRequest, "Invalid notification query.")
	if err != nil {
		return bad
	}
	for key, values := range q {
		if len(values) != 1 || values[0] == "" || (key != "cursor" && key != "maxResults" && key != "unread") {
			return bad
		}
	}
	_, size, err := httpapi.Page(q, 50, 100)
	if err != nil || size == 0 {
		return bad
	}
	unread, err := httpapi.Bool(q, "unread")
	if err != nil {
		return err
	}
	var before *time.Time
	var id int64
	if cursor := q.Get("cursor"); cursor != "" {
		stamp, key, _ := strings.Cut(cursor, ".")
		micros, ok := positive(stamp)
		at := time.UnixMicro(micros).UTC()
		if !ok || at.Year() > 9999 {
			return bad
		}
		before = &at
		id, ok = positive(key)
		if !ok {
			return bad
		}
	}
	rows, err := s.DB.Query(r.Context(), `SELECT n.id::text, p.key || '-' || i.number, i.summary, l.name, n.kind, `+updated+`,
			n.actor, a.display_name, n.created_at, n.read_at IS NOT NULL, n.comment_id::text,
			status.item->>'fromString', status.item->>'toString', ARRAY(SELECT x.id::text FROM issues x WHERE x.id=ANY(n.bulk_ids) AND `+access.VisibleIssue("x", "$1")+`), n.rule_name, n.project_key, n.message
		FROM (SELECT n.* FROM notifications n
			WHERE `+visible+` AND (NOT $2 OR n.read_at IS NULL)
				AND ($3::timestamptz IS NULL OR (n.created_at, n.id) < ($3, $4))
			ORDER BY n.created_at DESC, n.id DESC LIMIT $5) n
		JOIN issues i ON i.id = n.issue_id JOIN projects p ON p.id = i.project_id
		LEFT JOIN security_levels l ON l.id = i.level_id
		JOIN users a ON a.account_id = n.actor
		LEFT JOIN issue_changes c ON c.id = n.change_id AND c.issue_id = i.id AND n.kind = 'status'
		LEFT JOIN LATERAL jsonb_array_elements(c.items) status(item) ON status.item->>'field' = 'status'
		ORDER BY n.created_at DESC, n.id DESC`, u.AccountID, unread, before, id, size+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]item, 0, size)
	page := map[string]any{}
	for rows.Next() {
		if len(values) == int(size) {
			last := values[len(values)-1]
			page["nextCursor"] = strconv.FormatInt(last.Created.UnixMicro(), 10) + "." + last.ID
			rows.Close()
			break
		}
		var v item
		if err := rows.Scan(&v.ID, &v.IssueKey, &v.Summary, &v.SecurityLevel, &v.Kind, &v.Event, &v.Actor.AccountId, &v.Actor.DisplayName,
			&v.Created, &v.Read, &v.CommentID, &v.FromStatus, &v.ToStatus, &v.BulkIDs, &v.RuleName, &v.ProjectKey, &v.Message); err != nil {
			return err
		}
		v.Created = v.Created.UTC()
		values = append(values, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	page["values"] = values
	httpapi.JSON(w, http.StatusOK, page)
	return nil
}

func (s service) count(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var count int
	err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM (
		SELECT 1 FROM notifications n WHERE `+visible+` AND n.read_at IS NULL LIMIT 100) unread`, u.AccountID).Scan(&count)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]int{"count": count})
	return nil
}

var missing = httpapi.Fail(http.StatusNotFound, "The notification was not found.")

func (s service) setRead(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		Read *bool `json:"read"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.Read == nil {
		return httpapi.Invalid(map[string]string{"read": "Send true or false."})
	}
	id, ok := positive(r.PathValue("id"))
	if !ok {
		return missing
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE notifications n
		SET read_at = CASE WHEN $3 THEN COALESCE(n.read_at, statement_timestamp()) END
		WHERE `+visible+` AND n.id = $2`, u.AccountID, id, *body.Read)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return missing
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) readThrough(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		Through string `json:"through"`
	}](w, r)
	if err != nil {
		return err
	}
	id, ok := positive(body.Through)
	if !ok {
		return httpapi.Invalid(map[string]string{"through": "Send a notification ID."})
	}
	var found bool
	err = s.DB.QueryRow(r.Context(), `WITH boundary AS (
			SELECT n.created_at, n.id FROM notifications n WHERE `+visible+` AND n.id = $2
		), marked AS (
			UPDATE notifications n SET read_at = statement_timestamp() FROM boundary b
			WHERE `+visible+` AND n.read_at IS NULL AND (n.created_at, n.id) <= (b.created_at, b.id)
		) SELECT EXISTS(SELECT 1 FROM boundary)`, u.AccountID, id).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return missing
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Tell includes the owner if chosen. A rule acts without their participation.
func Tell(ctx context.Context, tx pgx.Tx, actor string, issue int64, targets []string, rule, project, message string) error {
	return write(ctx, tx, "rule", actor, issue, targets, &rule, &project, message)
}

// Message is Tell for something that the actor wrote, who gets no copy.
func Message(ctx context.Context, tx pgx.Tx, actor string, issue int64, targets []string, message string) error {
	return write(ctx, tx, "message", actor, issue, targets, nil, nil, message)
}

func write(ctx context.Context, tx pgx.Tx, kind, actor string, issue int64, targets []string, rule, project *string, message string) error {
	rows, err := tx.Query(ctx, `INSERT INTO notifications (recipient, issue_id, kind, actor, rule_name, project_key, message)
		SELECT u.account_id, i.id, $7::text, $1, $4, $5, $6 FROM issues i
		JOIN users u ON u.account_id = ANY($3::text[]) AND u.active AND NOT u.program AND ($7 = 'rule' OR u.account_id <> $1)
		WHERE i.id = $2 AND `+access.VisibleIssue("i", "$1")+`
			AND `+access.VisibleIssue("i", "u.account_id")+`
			AND `+choice("u.account_id", "i.project_id", "$7")+` <> 'none'
		RETURNING id, recipient`, actor, issue, targets, rule, project, message, kind)
	if err != nil {
		return err
	}
	return finish(ctx, tx, actor, rows)
}

// FinishBulk keeps a single inbox row. Put a mailable issue first so that
// the usual check of the recipient's settings can also run at send time.
func FinishBulk(ctx context.Context, tx pgx.Tx, job int64) error {
	_, err := tx.Exec(ctx, `WITH eligible AS (
		SELECT b.*,j.owner,`+choice("b.recipient", "i.project_id", "b.kind")+` AS delivery
		FROM bulk_recipients b JOIN bulk_jobs j ON j.id=b.job JOIN issues i ON i.id=b.issue_id
		WHERE b.job=$1 AND `+access.VisibleIssue("i", "b.recipient")+`)
		INSERT INTO notifications(recipient,actor,issue_id,kind,change_id,bulk_ids,bulk_kinds)
		SELECT recipient,owner,(array_agg(issue_id ORDER BY delivery,issue_id))[1],
		(array_agg(kind ORDER BY delivery,issue_id))[1],(array_agg(change_id ORDER BY delivery,issue_id))[1],
		array_agg(issue_id ORDER BY issue_id),array_agg(kind ORDER BY issue_id)
		FROM eligible WHERE delivery<>'none' GROUP BY recipient,owner`, job)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "DELETE FROM bulk_recipients WHERE job=$1", job)
	return err
}
