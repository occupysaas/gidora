package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// scimUser is an account as its provider describes it.
type scimUser struct {
	id, userName, externalID              string
	displayName, formatted, given, family string
	email, emailType                      string // both empty if the address is userName
	active                                bool   // as the provider said last
	accountEmail, accountName             string
	accountActive                         bool
	created, updated                      time.Time
}

const scimUsersFrom = " FROM scim_users s JOIN users u USING (account_id) WHERE s.provider = $1 AND NOT s.deleted"

var scimUserColumns = map[string]string{
	"id":          "s.account_id = ?",
	"username":    "lower(s.user_name) = lower(?)",
	"externalid":  "s.external_id = ?",
	"displayname": "lower(u.display_name) = lower(?)",
	"emails":      "email_matches(u.email, ?)",
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (c *scimCaller) users(ctx context.Context, db querier, where string, args ...any) ([]*scimUser, error) {
	rows, err := db.Query(ctx, `SELECT s.account_id, s.user_name, coalesce(s.external_id, ''), s.display_name, s.formatted_name,
		s.given_name, s.family_name, s.email_type, s.active, u.email::text, u.display_name, u.active, s.created_at, s.updated_at`+scimUsersFrom+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (*scimUser, error) {
		var u scimUser
		var kind *string
		err := row.Scan(&u.id, &u.userName, &u.externalID, &u.displayName, &u.formatted, &u.given, &u.family, &kind,
			&u.active, &u.accountEmail, &u.accountName, &u.accountActive, &u.created, &u.updated)
		if kind != nil {
			u.email, u.emailType = u.accountEmail, *kind
		}
		return &u, err
	})
}

func (c *scimCaller) user(ctx context.Context, db querier, id string) (*scimUser, error) {
	found, err := c.users(ctx, db, " AND s.account_id = $2", c.provider, id)
	if err == nil && len(found) == 0 {
		return nil, errScimMissing
	}
	if err != nil {
		return nil, err
	}
	return found[0], nil
}

func (c *scimCaller) userResource(u *scimUser) map[string]any {
	name := map[string]any{"formatted": u.accountName}
	if u.given != "" {
		name["givenName"] = u.given
	}
	if u.family != "" {
		name["familyName"] = u.family
	}
	email := map[string]any{"value": u.accountEmail, "primary": true}
	if u.emailType != "" {
		email["type"] = u.emailType
	}
	out := map[string]any{
		"schemas": []string{scimSchemas + "User"}, "id": u.id, "userName": u.userName, "displayName": u.accountName,
		"name": name, "emails": []any{email}, "active": u.accountActive, "meta": c.meta("User", u.id, u.created, u.updated),
	}
	if u.externalID != "" {
		out["externalId"] = u.externalID
	}
	return out
}

func listScimUsers(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	ctx, q, db := r.Context(), r.URL.Query(), c.accounts.DB
	start, count, err := scimPage(q, maxScimUsers)
	if err != nil {
		return err
	}
	where, args, err := scimFilter(q.Get("filter"), "User", scimUserColumns, []any{c.provider})
	if err != nil {
		return err
	}
	var total int
	if err := db.QueryRow(ctx, "SELECT count(*)"+scimUsersFrom+where, args...).Scan(&total); err != nil {
		return err
	}
	found, err := c.users(ctx, db, where+pageOf(start, count, "s.created_at, s.account_id"), args...)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, u := range found {
		out = append(out, c.userResource(u))
	}
	scimList(w, r, start, total, out)
	return nil
}

func getScimUser(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	u, err := c.user(r.Context(), c.accounts.DB, r.PathValue("id"))
	if err != nil {
		return err
	}
	scimJSON(w, http.StatusOK, chosenAttributes(r, c.userResource(u)))
	return nil
}

func (u *scimUser) apply(ctx context.Context, tx pgx.Tx, changes []scimOperation) error {
	return applySCIM("User", changes, func(op string, t scimTarget, value json.RawMessage) error {
		return u.set(ctx, tx, op, t, value)
	})
}

// set changes one attribute. Ones that Gidora doesn't have are ignored.
func (u *scimUser) set(ctx context.Context, tx pgx.Tx, op string, t scimTarget, value json.RawMessage) (err error) {
	if op == "remove" {
		value = nil
	}
	if t.attr == "emails" {
		return u.setEmails(ctx, tx, op, t, value)
	}
	if t.attr == "name" && t.filter == "" {
		return u.setName(op, t.sub, value)
	}
	switch t.attr {
	case "username", "externalid", "displayname", "active":
		if t.filter != "" || t.sub != "" {
			return errScimPath
		}
	case "name":
		return errScimPath
	}
	switch t.attr {
	case "username":
		if op == "remove" {
			return errScimReadOnly
		}
		if u.userName, err = scimText(value); err == nil && u.userName == "" {
			return errScimValue
		}
	case "externalid":
		u.externalID, err = scimText(value)
	case "displayname":
		u.displayName, err = scimText(value)
	case "active":
		if op == "remove" {
			return errScimReadOnly
		}
		active := looseBool(u.active)
		if value != nil && json.Unmarshal(value, &active) != nil {
			return errScimValue
		}
		u.active = bool(active)
	}
	return err
}

func (u *scimUser) setName(op, sub string, value json.RawMessage) error {
	if sub == "" {
		if value == nil {
			u.formatted, u.given, u.family = "", "", ""
			return nil
		}
		var parts map[string]json.RawMessage
		if json.Unmarshal(value, &parts) != nil {
			return errScimValue
		}
		// The whole name last, because its parts make it out of date.
		for _, last := range []bool{false, true} {
			for part, value := range parts {
				if part = strings.ToLower(part); part == "" || last != (part == "formatted") {
					continue
				}
				if string(value) == "null" {
					value = nil
				}
				if err := u.setName(op, part, value); err != nil {
					return err
				}
			}
		}
		return nil
	}
	parts := map[string]*string{"formatted": &u.formatted, "givenname": &u.given, "familyname": &u.family}
	part := parts[sub]
	if part == nil {
		return nil
	}
	text, err := scimText(value)
	if err != nil {
		return err
	}
	*part = text
	if sub != "formatted" {
		u.formatted = ""
	}
	return nil
}

type scimEmail struct {
	Value, Type string
	Primary     looseBool
}

var scimEmailFilter = regexp.MustCompile(`(?i)^\s*(type|value|primary)\s+eq\s+("(?:[^"\\]|\\.)*"|true|false)\s*$`)

// setEmails keeps one address, and its type so that a later path can name it.
func (u *scimUser) setEmails(ctx context.Context, tx pgx.Tx, op string, t scimTarget, value json.RawMessage) error {
	if t.sub != "" && t.sub != "value" {
		return nil // such as the type alone
	}
	kind := u.emailType
	if t.filter != "" {
		m := scimEmailFilter.FindStringSubmatch(t.filter)
		if m == nil {
			return errScimFilter
		}
		var wanted any
		raw := m[2]
		if raw[0] != '"' {
			raw = strings.ToLower(raw)
		}
		if json.Unmarshal([]byte(raw), &wanted) != nil {
			return errScimFilter
		}
		switch strings.ToLower(m[1]) {
		case "primary":
			if on, ok := wanted.(bool); !ok || !on {
				return nil // there is only the primary one
			}
		case "value":
			text, ok := wanted.(string)
			if !ok {
				return errScimFilter
			}
			// An earlier operation in this PATCH may have changed either value.
			address := u.email
			if address == "" {
				address = u.userName
			}
			var same bool
			if err := tx.QueryRow(ctx, "SELECT lower($1) = lower($2)", text, address).Scan(&same); err != nil {
				return err
			}
			if !same {
				return invalidSCIM("noTarget", "There is no such address.")
			}
		default:
			text, _ := wanted.(string)
			text = strings.ToLower(text)
			if text == "" {
				return errScimFilter
			}
			// Another type is another address, which isn't kept.
			if u.emailType != "" && text != strings.ToLower(u.emailType) {
				return nil
			}
			kind = text
		}
	}
	if op == "remove" || value == nil {
		u.email, u.emailType = "", ""
		return nil
	}
	if t.sub == "value" {
		text, err := scimText(value)
		if err != nil {
			return err
		}
		if text == "" {
			return errScimValue
		}
		u.email, u.emailType = text, kind
		return nil
	}
	list, err := oneOrMore[scimEmail](value)
	if err != nil {
		return err
	}
	var best *scimEmail
	rank := func(e *scimEmail) int {
		switch {
		case e == nil:
			return 0
		case bool(e.Primary):
			return 3
		case strings.EqualFold(e.Type, "work"):
			return 2
		}
		return 1
	}
	for i := range list {
		if e := &list[i]; rank(e) > rank(best) {
			best = e
		}
	}
	if best == nil {
		if op == "replace" {
			u.email, u.emailType = "", ""
		}
		return nil
	}
	// An address that is added next to the one kept only counts if it is the new main one.
	if op == "add" && t.filter == "" && u.email != "" && !bool(best.Primary) && !strings.EqualFold(best.Type, u.emailType) {
		return nil
	}
	best.Value = strings.TrimSpace(best.Value)
	if best.Value == "" || utf8.RuneCountInString(best.Type) > maxScimText {
		return errScimValue
	}
	u.email, u.emailType = best.Value, best.Type
	if best.Type == "" && t.filter != "" {
		u.emailType = kind
	}
	return nil
}

// account returns the address and the name that the account gets. The name is
// empty if the provider hasn't said any.
func (u *scimUser) account() (email, name string, err error) {
	if u.userName == "" {
		return "", "", invalidSCIM("invalidValue", "userName is missing.")
	}
	if email = u.email; email == "" {
		email = u.userName
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || utf8.RuneCountInString(email) > maxScimText {
		return "", "", invalidSCIM("invalidValue", "Send a valid email address in emails or as userName.")
	}
	for _, name := range []string{u.displayName, u.formatted, u.given + " " + u.family} {
		if name = cleanName(name); name != "" {
			if utf8.RuneCountInString(name) > maxScimText {
				return "", "", errScimValue
			}
			return email, name, nil
		}
	}
	return email, "", nil
}

func createScimUser(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	changes, err := scimChanges(w, r, maxScimUserBody)
	if err != nil {
		return err
	}
	u := &scimUser{active: true}
	ctx := r.Context()
	var saved *scimUser
	err = c.write(ctx, func(tx pgx.Tx) error {
		if err := u.apply(ctx, tx, changes); err != nil {
			return err
		}
		id, err := c.claim(ctx, tx, u)
		if err != nil {
			return err
		}
		if err := c.save(ctx, tx, id, u); err != nil {
			return err
		}
		saved, err = c.user(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	w.Header().Set("Location", c.base+"/Users/"+saved.id)
	scimJSON(w, http.StatusCreated, chosenAttributes(r, c.userResource(saved)))
	return nil
}

// trusted says if the provider may use the address, which doesn't depend on
// whether anyone has it.
func (c *scimCaller) trusted(ctx context.Context, tx pgx.Tx, email string) error {
	listed, trusted, err := domainTrust(ctx, tx, email, c.provider)
	if err == nil && listed && !trusted {
		return errScimDomain
	}
	return err
}

// claim makes the account that a provider asks for, or finds one that it may
// take over: the rules are those of signing in for the first time.
func (c *scimCaller) claim(ctx context.Context, tx pgx.Tx, u *scimUser) (id string, err error) {
	email, name, err := u.account()
	if err != nil {
		return "", err
	}
	if err := c.trusted(ctx, tx, email); err != nil {
		return "", err
	}
	var active, guarded, deleted, here, elsewhere bool
	var manager, externalID string
	issuer := c.openID.provider(c.provider).Issuer
	err = tx.QueryRow(ctx, `SELECT u.account_id, u.active, u.password_hash <> '' OR u.administrator,
			coalesce(s.provider, ''), coalesce(s.external_id, ''), coalesce(s.deleted, false),
			EXISTS (SELECT FROM oidc_links l WHERE l.account_id = u.account_id AND l.issuer = $2),
			EXISTS (SELECT FROM oidc_links l WHERE l.account_id = u.account_id AND l.issuer <> $2)
		FROM users u LEFT JOIN scim_users s USING (account_id) WHERE email_matches(u.email, $1)
		FOR NO KEY UPDATE OF u`, email, issuer).Scan(&id, &active, &guarded, &manager, &externalID, &deleted, &here, &elsewhere)
	if errors.Is(err, pgx.ErrNoRows) {
		if name == "" {
			name = email[:strings.LastIndexByte(email, '@')]
		}
		err = tx.QueryRow(ctx, "INSERT INTO users (email, display_name, password_hash) VALUES ($1, $2, '') RETURNING account_id", email, name).Scan(&id)
		if err != nil {
			return "", err
		}
		return id, c.manage(ctx, tx, id, u)
	}
	if err != nil {
		return "", err
	}
	main := c.provider == mainProvider
	reason := ""
	switch {
	case manager == c.provider && !deleted:
		return "", errScimTaken
	case manager == c.provider && externalID != u.externalID:
		reason = "deleted before with another externalId"
	case manager == c.provider:
		return id, nil // it comes back
	case manager != "":
		reason = "managed by another provider"
	case !active:
		reason = "inactive in Gidora"
	case guarded && !main:
		reason = "has a password or administrator rights"
	case elsewhere && !(main && here):
		reason = "linked to another provider"
	default:
		return id, c.manage(ctx, tx, id, u)
	}
	slog.Warn("SCIM may not manage an account", "provider", c.provider, "account", id, "reason", reason)
	return "", errScimAddress
}

func (c *scimCaller) manage(ctx context.Context, tx pgx.Tx, id string, u *scimUser) error {
	_, err := tx.Exec(ctx, "INSERT INTO scim_users (account_id, provider, user_name) VALUES ($1, $2, $3)", id, c.provider, u.userName)
	return err
}

// save writes what the provider says about an account that it manages.
func (c *scimCaller) save(ctx context.Context, tx pgx.Tx, id string, u *scimUser) error {
	email, name, err := u.account()
	if err != nil {
		return err
	}
	var same, active, administrator, blocked bool
	if err := tx.QueryRow(ctx, `SELECT email_matches(u.email, $3), u.active, u.administrator, s.blocked FROM users u JOIN scim_users s USING (account_id)
		WHERE u.account_id = $1 AND s.provider = $2 FOR NO KEY UPDATE OF u`, id, c.provider, email).Scan(&same, &active, &administrator, &blocked); err != nil {
		return err
	}
	if !same {
		if err := c.trusted(ctx, tx, email); err != nil {
			return err
		}
		if active && administrator {
			// With only a password, the address is needed to sign in.
			var linked bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM oidc_links WHERE account_id = $1 AND issuer = ANY($2))", id, c.issuers()).Scan(&linked); err != nil {
				return err
			}
			if !linked {
				if err := c.administratorLeft(ctx, tx, id); err != nil {
					return err
				}
			}
		}
	}
	// A password link may have gone to the old address.
	if _, err := tx.Exec(ctx, `UPDATE users SET email = $2, display_name = coalesce(nullif($3, ''), display_name),
		reset_hash = CASE WHEN $4 THEN reset_hash END,
		reset_until = CASE WHEN $4 THEN reset_until END WHERE account_id = $1`, id, email, name, same); err != nil {
		return err
	}
	if !same {
		if _, err := tx.Exec(ctx, "DELETE FROM password_requests WHERE account_id = $1", id); err != nil {
			return err
		}
	}
	var kind *string
	if u.email != "" {
		kind = &u.emailType
	}
	if _, err := tx.Exec(ctx, `UPDATE scim_users SET user_name = $2, external_id = nullif($3, ''), display_name = $4, formatted_name = $5,
		given_name = $6, family_name = $7, email_type = $8, active = $9, deleted = false, updated_at = now() WHERE account_id = $1`,
		id, u.userName, u.externalID, u.displayName, u.formatted, u.given, u.family, kind, u.active); err != nil {
		return err
	}
	if u.active && !blocked {
		_, err := tx.Exec(ctx, "UPDATE users SET active = true WHERE account_id = $1", id)
		return err
	}
	return c.deactivate(ctx, tx, id, active && administrator)
}

// deactivate ends all access. administrator says whether the account was an
// active administrator's until now.
func (c *scimCaller) deactivate(ctx context.Context, tx pgx.Tx, id string, administrator bool) error {
	if _, err := tx.Exec(ctx, "UPDATE users SET active = false WHERE account_id = $1", id); err != nil {
		return err
	}
	if administrator {
		if err := c.administratorLeft(ctx, tx, id); err != nil {
			return err
		}
	}
	return endAccess(ctx, tx, id)
}

func changeScimUser(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	changes, err := scimChanges(w, r, maxScimUserBody)
	if err != nil {
		return err
	}
	ctx, id := r.Context(), r.PathValue("id")
	var saved *scimUser
	err = c.write(ctx, func(tx pgx.Tx) error {
		u, err := c.user(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.Method == http.MethodPut {
			// Leaving these two out must not let anyone in or lose the connection.
			u = &scimUser{active: u.active, externalID: u.externalID}
		}
		if err := u.apply(ctx, tx, changes); err != nil {
			return err
		}
		if err := c.save(ctx, tx, id, u); err != nil {
			return err
		}
		saved, err = c.user(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	scimJSON(w, http.StatusOK, chosenAttributes(r, c.userResource(saved)))
	return nil
}

// deleteScimUser deactivates the account and hides it from the provider.
func deleteScimUser(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
	ctx, id := r.Context(), r.PathValue("id")
	err := c.write(ctx, func(tx pgx.Tx) error {
		if _, err := c.user(ctx, tx, id); err != nil {
			return err
		}
		var administrator bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR NO KEY UPDATE", id).Scan(&administrator); err != nil {
			return err
		}
		if err := c.deactivate(ctx, tx, id, administrator); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE scim_users SET active = false, deleted = true, updated_at = now() WHERE account_id = $1", id); err != nil {
			return err
		}
		var left []string
		if err := tx.QueryRow(ctx, `WITH gone AS (DELETE FROM scim_group_members WHERE account_id = $1 RETURNING group_id)
			SELECT ARRAY(SELECT name FROM scim_groups WHERE id IN (SELECT group_id FROM gone))`, id).Scan(&left); err != nil {
			return err
		}
		return c.syncGroups(ctx, tx, c.provider, left)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
