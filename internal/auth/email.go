package auth

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/mail"
)

// EmailRoutes adds what administrators need for email, and people's language.
func (s *Service) EmailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rest/gidora/1/email", s.Require(s.emailSettings))
	mux.HandleFunc("PUT /rest/gidora/1/email", s.Require(signedInOnly(s.changeEmailSettings)))
	mux.HandleFunc("POST /rest/gidora/1/email/test", s.Require(signedInOnly(s.testEmail)))
	mux.HandleFunc("POST /rest/gidora/1/email/password-link", s.Require(signedInOnly(s.emailLink)))
	mux.HandleFunc("POST /rest/gidora/1/people/{accountId}/invitation", s.Require(signedInOnly(s.emailInvitation)))
	mux.HandleFunc("PUT /rest/gidora/1/language", s.Require(s.setLanguage))
}

var errNoEmail = httpapi.Fail(http.StatusConflict, "Email isn't set up.")
var errPasswordsOn = httpapi.Fail(http.StatusConflict, "Passwords are turned on. Send a password link instead.")

func (s *Service) emailSettings(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	var out api.EmailSettings
	out.SignIn = api.EmailSettingsSignInNone
	if s.Mail != nil {
		out = api.EmailSettings{Server: s.Mail.Server(), From: s.Mail.From(), SignIn: api.EmailSettingsSignIn(s.Mail.SignIn())}
	}
	if err := s.DB.QueryRow(r.Context(), "SELECT comment_text FROM email_settings").Scan(&out.CommentText); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// changeEmailSettings also works without a mail server, so that the choice can
// be made before the first email goes out.
func (s *Service) changeEmailSettings(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	// A pointer, so that leaving it out isn't taken for false.
	body, err := httpapi.Read[struct {
		CommentText *bool `json:"commentText"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.CommentText == nil {
		return httpapi.Invalid(map[string]string{"commentText": "Send true or false."})
	}
	if err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "UPDATE email_settings SET comment_text = $1", *body.CommentText)
		return err
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) setLanguage(w http.ResponseWriter, r *http.Request, u User) error {
	language, err := httpapi.Read[string](w, r)
	if err != nil {
		return err
	}
	if !mail.Known(language) {
		return httpapi.Fail(http.StatusBadRequest, "Send a language such as en or pt-BR.")
	}
	if _, err := s.DB.Exec(r.Context(), "UPDATE users SET language = $2 WHERE account_id = $1", u.AccountID, language); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) language(r *http.Request, u User) (language string, err error) {
	err = s.DB.QueryRow(r.Context(), "SELECT coalesce(language, '') FROM users WHERE account_id = $1", u.AccountID).Scan(&language)
	return language, err
}

// send answers with what the mail server said, which only administrators see.
func (s *Service) send(w http.ResponseWriter, r *http.Request, m mail.Message) error {
	if err := s.Mail.Send(r.Context(), m); err != nil {
		return httpapi.Fail(http.StatusBadGateway, err.Error())
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) testEmail(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	if s.Mail == nil {
		return errNoEmail
	}
	language, err := s.language(r, u)
	if err != nil {
		return err
	}
	return s.send(w, r, mail.Message{To: u.Email, Language: language, Text: mail.Phrase{Key: "email.testText"}})
}

// emailLink sends a password link that was just made. The database has only its
// hash, so the administrator's page sends it along.
func (s *Service) emailLink(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	body, err := httpapi.Read[api.PasswordLink](w, r)
	if err != nil {
		return err
	}
	if s.Mail == nil {
		return errNoEmail
	}
	mine, err := s.language(r, u)
	if err != nil {
		return err
	}
	m := mail.Message{
		Text:   mail.Phrase{Key: "email.link", Values: map[string]string{"actor": u.DisplayName}},
		Button: mail.Phrase{Key: "password.set"},
		Link:   s.Origin(r) + "/password#" + body.Token,
		Note:   mail.Phrase{Key: "email.linkNote"},
	}
	err = s.DB.QueryRow(r.Context(), `SELECT email::text, coalesce(language, $2) FROM users
		WHERE active AND reset_hash = $1 AND reset_until > clock_timestamp()`,
		hashSecret(body.Token), mine).Scan(&m.To, &m.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(http.StatusNotFound, "The password link was not found.")
	}
	if err != nil {
		return err
	}
	return s.send(w, r, m)
}

// emailInvitation tells someone that they have an account, and where to sign
// in. It is for servers without passwords: with them, the password link is the
// invitation. The email has no secret, so it can be sent again and nothing is
// stored.
func (s *Service) emailInvitation(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	if s.Mail == nil {
		return errNoEmail
	}
	mine, err := s.language(r, u)
	if err != nil {
		return err
	}
	ctx, site := r.Context(), s.Origin(r)
	m := mail.Message{
		Text:   mail.Phrase{Key: "email.invitation", Values: map[string]string{"actor": u.DisplayName}},
		Button: mail.Phrase{Key: "signIn.submit"},
		Link:   site + "/sign-in",
		Note:   mail.Phrase{Key: "email.why", Values: map[string]string{"site": site}},
	}
	err = s.administer(ctx, u, func(tx pgx.Tx) error {
		if err := passwordsAllowed(ctx, tx); err == nil {
			return errPasswordsOn
		} else if err != errNoPasswords {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT email::text, coalesce(language, $2) FROM users WHERE account_id = $1 AND active AND NOT program",
			r.PathValue("accountId"), mine).Scan(&m.To, &m.Language)
		if errors.Is(err, pgx.ErrNoRows) {
			return missingPerson
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.send(w, r, m)
}
