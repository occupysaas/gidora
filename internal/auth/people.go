package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) PeopleRoutes(mux *http.ServeMux) {
	const people = "/rest/gidora/1/people"
	mux.HandleFunc("GET "+people, s.Require(s.listPeople))
	mux.HandleFunc("POST "+people, s.Require(signedInOnly(s.createPerson)))
	mux.HandleFunc("POST /rest/api/3/user", s.Require(s.createPerson))
	mux.HandleFunc("PUT "+people+"/{accountId}", s.Require(signedInOnly(s.changeAccount)))
	mux.HandleFunc("DELETE "+people+"/{accountId}/provider", s.Require(signedInOnly(s.releaseAccount)))
	mux.HandleFunc("POST "+people+"/{accountId}/link", s.Require(signedInOnly(s.passwordLink)))
	mux.HandleFunc("PUT /rest/gidora/1/password", s.Require(signedInOnly(s.changePassword)))
	mux.HandleFunc("POST /rest/gidora/1/password", httpapi.Handle(s.resetPassword))
	mux.HandleFunc("POST /rest/gidora/1/password/forgotten", httpapi.Handle(s.forgottenPassword))
}

var adminOnly = httpapi.Fail(403, "Only server administrators can manage accounts.")
var missingPerson = httpapi.Fail(404, "The person was not found.")

func (s *Service) listPeople(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 25, 100)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT "+Columns+`, EXISTS (SELECT FROM oidc_links WHERE account_id = u.account_id), m.provider, m.provider IS NOT NULL AND NOT m.active
		FROM users u LEFT JOIN scim_users m USING (account_id)
		WHERE u.account_id IN (SELECT visible_users($1)) AND EXISTS
        (SELECT 1 FROM users v WHERE v.account_id = $1 AND v.administrator AND v.active) AND
		(strpos(lower(u.display_name), lower($2)) > 0 OR strpos(u.email::text, lower($2)) > 0)
		ORDER BY lower(u.display_name), u.account_id LIMIT $3 OFFSET $4`, u.AccountID, q.Get("query"), size, start)
	if err != nil {
		return err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Person, error) {
		var v User
		var linked, ended bool
		var manager *string
		err := row.Scan(&v.AccountID, &v.Email, &v.DisplayName, &v.Administrator, &v.Active, &v.TimeZone, &linked, &manager, &ended)
		out := api.Person{User: v.API(s.Origin(r), u), Administrator: v.Administrator, OidcLinked: linked}
		if manager != nil {
			out.ManagedBy, out.DeactivatedByProvider = &api.SignInProvider{Id: *manager, Name: s.openID.name(*manager)}, &ended
		}
		return out, err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, out)
	return nil
}

// Serialize account administration and check the caller again after waiting.
func (s *Service) administer(ctx context.Context, u User, change func(pgx.Tx) error) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	return s.begin(ctx, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if err := lockAdministration(ctx, tx); err != nil {
			return err
		}
		var allowed bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1", u.AccountID).Scan(&allowed); err != nil {
			return err
		}
		if !access.Administer.Allows(allowed, nil) {
			return adminOnly
		}
		return change(tx)
	})
}

func (s *Service) createPerson(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	invite := r.URL.Path != "/rest/api/3/user"
	var in api.Invitation
	if invite {
		body, err := httpapi.Read[api.Invitation](w, r)
		if err != nil {
			return err
		}
		in = body
	} else {
		body, err := httpapi.Read[api.NewUserDetails](w, r)
		if err != nil {
			return err
		}
		if body.Products == nil || body.Password != nil {
			return httpapi.Fail(400, "Send products and omit password. An administrator can issue a password link.")
		}
		in.Email = body.EmailAddress
		in.Name = "User"
		if body.DisplayName != nil {
			in.Name = *body.DisplayName
		}
	}
	person := User{DisplayName: strings.TrimSpace(in.Name), Email: strings.TrimSpace(in.Email), Administrator: in.Administrator, Active: true}
	if person.DisplayName == "" {
		return httpapi.Invalid(map[string]string{"name": "Enter a name."})
	}
	if a, err := mail.ParseAddress(person.Email); err != nil || a.Address != person.Email {
		return httpapi.Invalid(map[string]string{"email": "Enter a valid email address."})
	}
	ctx := r.Context()
	token := newSecret()
	err := s.administer(ctx, u, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO users(email, display_name, password_hash, administrator)
		VALUES ($1, $2, $3, $4) RETURNING account_id, email::text, time_zone`, person.Email, person.DisplayName, "", person.Administrator).Scan(&person.AccountID, &person.Email, &person.TimeZone)
		if err != nil || !invite {
			return err
		}
		if err := passwordsAllowed(ctx, tx); err == errNoPasswords {
			token = "" // the account is all they need
			return nil
		} else if err != nil {
			return err
		}
		return issueLink(ctx, tx, person.AccountID, token)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "users_email" {
		return httpapi.Invalid(map[string]string{"email": "Another account uses this address."})
	}
	if err != nil {
		return err
	}
	if invite {
		httpapi.JSON(w, 200, api.PasswordLink{Token: token})
	} else {
		httpapi.JSON(w, 201, person.API(s.Origin(r), u))
	}
	return nil
}

func issueLink(ctx context.Context, tx pgx.Tx, id, token string) error {
	done, err := tx.Exec(ctx, `UPDATE users SET reset_hash = $2, reset_until = clock_timestamp() + interval '168 hours'
		WHERE account_id = $1 AND active AND NOT program`, id, hashSecret(token))
	if err == nil && done.RowsAffected() == 0 {
		return missingPerson
	}
	return err
}

func (s *Service) passwordLink(w http.ResponseWriter, r *http.Request, u User) error {
	token := newSecret()
	err := s.administer(r.Context(), u, func(tx pgx.Tx) error {
		if err := passwordsAllowed(r.Context(), tx); err != nil {
			return err
		}
		return issueLink(r.Context(), tx, r.PathValue("accountId"), token)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.PasswordLink{Token: token})
	return nil
}

func (s *Service) changeAccount(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	body, err := httpapi.Read[api.AccountChange](w, r)
	if err != nil {
		return err
	}
	if body.Active == nil && body.Administrator == nil {
		return httpapi.Fail(400, "Choose an account change.")
	}
	ctx, id := r.Context(), r.PathValue("accountId")
	err = s.administer(ctx, u, func(tx pgx.Tx) error {
		var program bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM users WHERE account_id = $1 AND program)", id).Scan(&program); err != nil {
			return err
		}
		if program {
			return httpapi.Fail(400, "This is the account of a program. Change the program instead.")
		}
		if body.Active != nil {
			if err := decideByHand(ctx, tx, id, *body.Active); err != nil {
				return err
			}
		}
		var active bool
		err := tx.QueryRow(ctx, `UPDATE users SET active = coalesce($2, active), administrator = coalesce($3, administrator)
		WHERE account_id = $1 RETURNING active`, id, body.Active, body.Administrator).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return missingPerson
		}
		if err != nil {
			return err
		}
		var anyAdmin bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE active AND administrator)").Scan(&anyAdmin); err != nil {
			return err
		}
		if !anyAdmin {
			return httpapi.Fail(400, "Keep at least one active administrator.")
		}
		if !active {
			return endAccess(ctx, tx, id)
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

// endAccess ends every way in that an account has just now. Unfinished links to
// providers go with their sessions. The caller has made the account inactive.
func endAccess(ctx context.Context, tx pgx.Tx, id string) error {
	for _, sql := range []string{
		"UPDATE users SET reset_hash = NULL, reset_until = NULL WHERE account_id = $1",
		"DELETE FROM password_requests WHERE account_id = $1",
		"DELETE FROM sessions WHERE account_id = $1",
		"DELETE FROM api_tokens WHERE account_id = $1",
		"DELETE FROM oauth_grants WHERE account_id = $1",
	} {
		if _, err := tx.Exec(ctx, sql, id); err != nil {
			return err
		}
	}
	return nil
}

// decideByHand remembers what an administrator does with an account that a
// provider manages, so that neither lets in someone whom the other keeps out.
func decideByHand(ctx context.Context, tx pgx.Tx, id string, active bool) error {
	if _, err := tx.Exec(ctx, "UPDATE scim_users SET blocked = NOT $2 WHERE account_id = $1", id, active); err != nil || !active {
		return err
	}
	var ended bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM scim_users WHERE account_id = $1 AND NOT active)", id).Scan(&ended)
	if err == nil && ended {
		return httpapi.Fail(409, "The sign-in provider deactivated this account. Manage it in Gidora first.")
	}
	return err
}

// releaseAccount ends a provider's part in an account and leaves it as it is.
func (s *Service) releaseAccount(w http.ResponseWriter, r *http.Request, u User) error {
	err := s.administer(r.Context(), u, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), "DELETE FROM scim_users WHERE account_id = $1", r.PathValue("accountId"))
		if err == nil && tag.RowsAffected() == 0 {
			return httpapi.Fail(404, "No provider manages this account.")
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Service) resetPassword(w http.ResponseWriter, r *http.Request) error {
	body, err := httpapi.Read[api.PasswordReset](w, r)
	if err != nil {
		return err
	}
	return s.setPassword(w, r, body.Password, body.Token, User{}, "")
}

func (s *Service) changePassword(w http.ResponseWriter, r *http.Request, u User) error {
	body, err := httpapi.Read[api.PasswordChange](w, r)
	if err != nil {
		return err
	}
	return s.setPassword(w, r, body.Password, "", u, body.Current)
}

var (
	errCurrent = httpapi.Invalid(map[string]string{"current": "Enter your current password."})
	errLink    = httpapi.Invalid(map[string]string{"token": "Request a new password link."})
)

// setPassword is for u with their current password, or for whoever has a link.
func (s *Service) setPassword(w http.ResponseWriter, r *http.Request, password, token string, u User, current string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		return httpapi.Invalid(map[string]string{"password": "Use 12 to 128 characters."})
	}
	ctx, id := r.Context(), u.AccountID
	change := func(tx pgx.Tx) error {
		if err := passwordsAllowed(ctx, tx); err != nil {
			return err
		}
		var keep []byte
		if id == "" {
			var err error
			if id, err = linked(ctx, tx, token); err != nil {
				return err
			}
		} else {
			cookie, err := r.Cookie(cookieName)
			if err != nil {
				return errSignIn
			}
			keep = hashSecret(cookie.Value)
			var hash string
			err = tx.QueryRow(ctx, "SELECT password_hash FROM users WHERE account_id = $1 AND active FOR UPDATE", id).Scan(&hash)
			if errors.Is(err, pgx.ErrNoRows) {
				return errSignIn
			}
			if err != nil {
				return err
			}
			if !passwordMatches(current, hash) {
				return errCurrent
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE users SET password_hash = $2, reset_hash = NULL, reset_until = NULL WHERE account_id = $1", id, hashPassword(password)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM password_requests WHERE account_id = $1", id); err != nil {
			return err
		}
		return endSessions(ctx, tx, id, keep)
	}
	if u.AccountID != "" {
		if err := s.change(w, r, u, current, change); err != nil {
			return err
		}
	} else if err := pgx.BeginFunc(ctx, s.DB, change); err == errLink {
		return s.wrongSecret(w, r, err)
	} else if err != nil {
		return err
	} else if err := s.remember(w, r, id); err != nil {
		// Whoever can't sign in because of a stranger's attempts gets in with a link.
		slog.Error("remember browser", "error", err)
	}
	w.WriteHeader(204)
	return nil
}

func endSessions(ctx context.Context, tx pgx.Tx, id string, keep []byte) error {
	_, err := tx.Exec(ctx, "DELETE FROM sessions WHERE account_id = $1 AND token_hash IS DISTINCT FROM $2", id, keep)
	return err
}
