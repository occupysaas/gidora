package issues

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// NewComment is what a request says about a comment to add or change.
type NewComment struct {
	Body       json.RawMessage
	Visibility *Visibility // nil when the request doesn't mention it
}

// Visibility says that a comment is only for a role or group, in the API's
// words. The zero value is a comment for everyone who can see the issue. One
// without a name is left only to its author, because the role or group is gone.
type Visibility struct {
	Type       string  `json:"type"`
	Value      string  `json:"value"`
	Identifier *string `json:"identifier"`
}

// Everyone says whether v limits nothing.
func (v Visibility) Everyone() bool { return v.Type == "" }

// Limits is a visibility with the ID of the role or group.
type Limits struct {
	kind  *string
	role  *int64
	group *string
}

const wrongVisibility = "Send null, or a type of role or group with the name as value or the identifier."

// readVisibility accepts only what it understands completely.
func readVisibility(raw json.RawMessage) (*Visibility, string) {
	if string(raw) == "null" {
		return &Visibility{}, ""
	}
	var parts map[string]json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return nil, wrongVisibility
	}
	for name := range parts {
		if name != "type" && name != "value" && name != "identifier" {
			return nil, wrongVisibility
		}
	}
	var v Visibility
	if json.Unmarshal(raw, &v) != nil || v.Type != "role" && v.Type != "group" || strings.ContainsRune(v.Value+deref(v.Identifier), 0) {
		return nil, wrongVisibility
	}
	return &v, ""
}

// Groups returns what names the group, for the locks that a change starts with.
func (v *Visibility) Groups() (names []string) {
	if v != nil && v.Type == "group" {
		for _, name := range []string{v.Value, deref(v.Identifier)} {
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

// Limits finds the role that u has in the project, or the group that u is in.
// Other people's are refused like ones that don't exist, because writers should
// be able to read what they write there. The caller has locked both. A refusal
// is an error of field.
func (v *Visibility) Limits(ctx context.Context, tx pgx.Tx, u auth.User, project int64, field string) (l Limits, err error) {
	if v == nil || v.Everyone() {
		return l, nil
	}
	l.kind = &v.Type
	name, id := v.Value, deref(v.Identifier)
	message := "Choose a role that you have in this project."
	if v.Type == "role" {
		// The identifier of a role is its name as well.
		err = tx.QueryRow(ctx, `SELECT r.id FROM roles r WHERE ($1 <> '' OR $2 <> '')
			AND ($1 = '' OR lower(r.name) = lower($1)) AND ($2 = '' OR lower(r.name) = lower($2))
			AND r.id IN (SELECT m.role_id FROM project_roles m WHERE m.project_id = $3 AND m.account_id = $4)
			AND $3 IN (SELECT visible_projects($4))`, name, id, project, u.AccountID).Scan(&l.role)
	} else {
		message = "Choose a group that you are in."
		err = tx.QueryRow(ctx, `SELECT g.id::text FROM groups g WHERE ($1 <> '' OR $2 <> '')
			AND ($1 = '' OR lower(g.name) = lower($1)) AND ($2 = '' OR g.id::text = $2)
			AND g.id IN (SELECT p.group_id FROM group_people p WHERE p.account_id = $3)`, name, id, u.AccountID).Scan(&l.group)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpapi.Invalid(map[string]string{field: message})
	}
	return l, err
}

// ReadComment returns a new comment, or what is wrong by field. Everything else
// is refused: a comment whose visibility was dropped would be shown to too many.
func ReadComment(in map[string]json.RawMessage) (NewComment, map[string]string) {
	errs := map[string]string{}
	var c NewComment
	for name, value := range in {
		switch {
		case name == "visibility":
			var message string
			if c.Visibility, message = readVisibility(value); message != "" {
				errs[name] = message
			}
		case name == "body" || string(value) == "null":
		default:
			errs[name] = "This field doesn't exist or can't be set."
		}
	}
	c.Body = in["body"]
	if c.Body == nil || string(c.Body) == "null" {
		errs["body"] = "Enter a comment."
	} else if message := CheckDocument(c.Body); message != "" {
		errs["body"] = message
	} else if emptyComment(c.Body) {
		errs["body"] = "Enter a comment."
	}
	return c, errs
}

// emptyComment reports whether a document has nothing but blank paragraphs.
func emptyComment(body json.RawMessage) bool {
	var doc struct {
		Content []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"content"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return false
	}
	for _, block := range doc.Content {
		if block.Type != "paragraph" {
			return false
		}
		for _, part := range block.Content {
			if part.Type != "hardBreak" && (part.Type != "text" || strings.TrimSpace(part.Text) != "") {
				return false
			}
		}
	}
	return true
}

// commentToAdd reads the operations on comments in a move: one addition.
func commentToAdd(operations []map[string]json.RawMessage) (NewComment, string) {
	if len(operations) != 1 || operations[0]["add"] == nil {
		return NewComment{}, "Add one comment. Moves can't change or remove comments."
	}
	var in map[string]json.RawMessage
	if json.Unmarshal(operations[0]["add"], &in) != nil {
		return NewComment{}, "Enter a comment."
	}
	c, errs := ReadComment(in)
	for _, name := range []string{"visibility", "body"} {
		if errs[name] != "" {
			return NewComment{}, errs[name]
		}
	}
	for name := range errs {
		return NewComment{}, "A comment has only a body and a visibility, not " + name + "."
	}
	return c, ""
}

// AddComment stores a comment on an issue that the transaction has locked, and
// returns its ID. The caller checks the permission, and adds watchers and
// notifications.
func AddComment(ctx context.Context, tx pgx.Tx, u auth.User, issueID int64, body json.RawMessage, l Limits) (id int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO comments (issue_id, author_account_id, body, created_at, visibility, role_id, group_id, rule_id)
		SELECT id, $2, $3, clock_timestamp(), $4, $5, $6::text::uuid, nullif($7::bigint, 0) FROM issues
		WHERE id = $1 AND `+access.VisibleIssue("issues", "$2")+` RETURNING id`, issueID, u.AccountID, body, l.kind, l.role, l.group, events.Rule(ctx)).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, events.Queue(ctx, tx, events.Event{Kind: events.CommentCreated, Actor: u.AccountID, Issue: issueID, Comment: id})
}

// LimitComment changes who can see a comment that the caller has locked.
func LimitComment(ctx context.Context, tx pgx.Tx, u auth.User, id int64, l Limits) error {
	_, err := tx.Exec(ctx, `UPDATE comments c SET visibility = $3, role_id = $4, group_id = $5::text::uuid
		FROM issues i WHERE c.id = $1 AND i.id = c.issue_id AND `+access.VisibleIssue("i", "$2")+` AND `+access.VisibleComment("c", "i", "$2"),
		id, u.AccountID, l.kind, l.role, l.group)
	return err
}

// SameVisibility says whether a request repeats the visibility that a comment has. As in
// Limits, either the name or the identifier is enough.
func SameVisibility(sent, has Visibility) bool {
	id, hasID := "", ""
	if sent.Identifier != nil {
		id = *sent.Identifier
	}
	if has.Identifier != nil {
		hasID = *has.Identifier
	}
	if sent.Value == "" && id == "" {
		return sent.Type == has.Type && has.Value == ""
	}
	return sent.Type == has.Type && (sent.Value == "" || strings.EqualFold(sent.Value, has.Value)) && (id == "" || strings.EqualFold(id, hasID))
}

// commentFields returns the "comment" field of these issues for viewer. The
// caller says whether the request wants it.
func (s *Service) commentFields(r *http.Request, db metadata.Querier, viewer auth.User, found []issue) (map[int64]map[string]any, error) {
	if s.Comments == nil {
		return nil, nil
	}
	return s.Comments(r, db, viewer, idsOf(found))
}
