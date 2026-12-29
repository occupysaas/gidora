// Package auth knows who is making a request: people signed in through the web
// app, and API clients with an email address and an API token.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	netmail "net/mail"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/pictures"
)

const (
	cookieName  = "gidora_session"
	sessionLife = 30 * 24 * time.Hour
	tokenPrefix = "gidora_"

	minPassword = 12
	maxPassword = 128
)

// User is a person with an account.
type User struct {
	Program       string // Set only for a delegated access token.
	GrantID       int64
	AccountID     string
	Email         string // Empty for the account of a program.
	DisplayName   string
	Administrator bool
	Active        bool
	TimeZone      string
	// Outside marks a viewer whose answers go to another system. It gets no
	// email addresses and time zones, not even the viewer's own.
	Outside bool
}

// IsProgram reports whether u is the own account of a program, not a person.
func (u User) IsProgram() bool { return u.Email == "" }

// API returns u in the API's format. The email address and the time zone are
// only for u and for administrators. Others get UTC.
func (u User) API(origin string, viewer User) api.User {
	accountType, zone := api.UserAccountType("atlassian"), "UTC"
	self := origin + "/rest/api/3/user?accountId=" + url.QueryEscape(u.AccountID)
	links := pictures.OwnerURLs(origin, "user", u.AccountID)
	out := api.User{
		Self: &self, AccountId: &u.AccountID, AccountType: &accountType,
		DisplayName: &u.DisplayName, Active: &u.Active, TimeZone: &zone,
		AvatarUrls: &api.AvatarUrlsBean{N16x16: new(links["16x16"]), N24x24: new(links["24x24"]), N32x32: new(links["32x32"]), N48x48: new(links["48x48"])},
	}
	if u.IsProgram() {
		accountType = "app"
		return out
	}
	if !viewer.Outside && (u.AccountID == viewer.AccountID || viewer.Administrator) {
		out.EmailAddress = &u.Email
		out.TimeZone = &u.TimeZone
	}
	return out
}

// Service signs people in and checks requests.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
	// Mail is nil if email isn't set up.
	Mail *mail.Sender
	// Proxies are the networks of proxies that say where a request comes from.
	Proxies []netip.Prefix
	// openID is set by OIDCRoutes.
	openID *openID
	// waiting and sending have a place for each email about a forgotten password.
	waiting, sending chan struct{}
}

var errSignIn = httpapi.Fail(http.StatusUnauthorized, "Sign in, or send an email address and API token that work.")

// Require passes the signed-in user to h, and answers 401 if there is none.
func (s *Service) Require(h func(http.ResponseWriter, *http.Request, User) error) http.HandlerFunc {
	return httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		user, ok, err := s.user(r)
		if err != nil {
			return err
		}
		if !ok {
			// A program with an expired access token has to hear that, to get a new one.
			if sent := r.Header.Get("Authorization"); sent != "" && !strings.Contains(sent, " oat_") {
				return s.wrongSecret(w, r, errSignIn)
			}
			return errSignIn
		}
		return h(w, r, user)
	})
}

// Maybe passes the signed-in user to h, with signedIn false for a caller
// without credentials. Credentials that don't work still answer 401.
func (s *Service) Maybe(h func(w http.ResponseWriter, r *http.Request, u User, signedIn bool) error) http.HandlerFunc {
	return httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		user, ok, err := s.user(r)
		if err != nil {
			return err
		}
		if !ok && r.Header.Get("Authorization") != "" {
			if !strings.Contains(r.Header.Get("Authorization"), " oat_") {
				return s.wrongSecret(w, r, errSignIn)
			}
			return errSignIn
		}
		return h(w, r, user, ok)
	})
}

// RequireProgram is for operations that answer 403 for every other caller.
func (s *Service) RequireProgram(h func(http.ResponseWriter, *http.Request, User) error) http.HandlerFunc {
	return httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		u, ok, err := s.user(r)
		if err != nil {
			return err
		}
		if !ok || u.Program == "" {
			return httpapi.Fail(403, "Use a program access token with the required permissions.")
		}
		return h(w, r, u)
	})
}

// SignedIn checks the audience of a public or private announcement.
func (s *Service) SignedIn(r *http.Request) (bool, error) {
	_, ok, err := s.user(r)
	return ok, err
}

// user finds who sent r. A request with an Authorization header never falls
// back to the session, so a client with a bad token finds out.
func (s *Service) user(r *http.Request) (User, bool, error) {
	if r.Header.Get("Authorization") != "" {
		scheme, value, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if strings.EqualFold(scheme, "Bearer") {
			if strings.HasPrefix(value, "oat_") {
				return s.delegated(r, value)
			}
			if strings.HasPrefix(value, tokenPrefix) {
				return s.userByToken(r.Context(), "", value)
			}
		}
		email, token, ok := r.BasicAuth()
		if !ok || email == "" {
			return User{}, false, nil
		}
		return s.userByToken(r.Context(), email, token)
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return User{}, false, nil
	}
	return s.one(r.Context(), `SELECT `+Columns+` FROM users u JOIN sessions s USING (account_id)
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.active`, hashSecret(cookie.Value))
}

func (s *Service) userByToken(ctx context.Context, email, token string) (User, bool, error) {
	hash := hashSecret(token)
	user, ok, err := s.one(ctx, `SELECT `+Columns+` FROM users u JOIN api_tokens t USING (account_id)
		WHERE t.token_hash = $1 AND ($2 = '' OR email_matches(u.email, $2)) AND u.active`, hash, email)
	if err != nil || !ok {
		return user, ok, err
	}
	// Once a minute is exact enough, and saves a write on most requests.
	_, err = s.DB.Exec(ctx, `UPDATE api_tokens SET last_used_at = now()
		WHERE token_hash = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, hash)
	return user, true, err
}

// Columns are the columns of users, as u, that ScanUser reads.
const Columns = "u.account_id, coalesce(u.email::text, ''), u.display_name, u.administrator, u.active, u.time_zone"

// ScanUser reads a row of Columns.
func ScanUser(row pgx.CollectableRow) (User, error) {
	var u User
	err := row.Scan(&u.AccountID, &u.Email, &u.DisplayName, &u.Administrator, &u.Active, &u.TimeZone)
	return u, err
}

func (s *Service) one(ctx context.Context, sql string, args ...any) (User, bool, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return User{}, false, err
	}
	user, err := pgx.CollectExactlyOneRow(rows, ScanUser)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	return user, err == nil, err
}

// Users returns the accounts with these IDs, by ID.
func (s *Service) Users(ctx context.Context, ids []string) (map[string]User, error) {
	return ReadUsers(ctx, s.DB, ids)
}

// ReadUsers is Users for a transaction, which must not wait for a second connection.
func ReadUsers(ctx context.Context, db querier, ids []string) (map[string]User, error) {
	rows, err := db.Query(ctx, "SELECT "+Columns+" FROM users u WHERE u.account_id = ANY($1)", ids)
	if err != nil {
		return nil, err
	}
	users, err := pgx.CollectRows(rows, ScanUser)
	out := make(map[string]User, len(users))
	for _, u := range users {
		out[u.AccountID] = u
	}
	return out, err
}

// ErrEmailTaken means that an account already has the email address.
var ErrEmailTaken = errors.New("another account uses this email address")

// AddUser creates an account and returns its ID.
func AddUser(ctx context.Context, db *pgxpool.Pool, u User, password string) (string, error) {
	if a, err := netmail.ParseAddress(u.Email); err != nil || a.Address != u.Email {
		return "", errors.New("the email address is not valid")
	}
	u.DisplayName = strings.TrimSpace(u.DisplayName)
	if u.DisplayName == "" {
		return "", errors.New("the name is empty")
	}
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		return "", errors.New("the password must have at least 12 and at most 128 characters")
	}
	var id string
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, "", "cli"); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO users (email, display_name, password_hash, administrator)
		VALUES ($1, $2, $3, $4) RETURNING account_id`, u.Email, u.DisplayName, hashPassword(password), u.Administrator).Scan(&id)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "users_email" {
		return "", ErrEmailTaken
	}
	return id, err
}

// Secrets have 130 random bits or more, so a fast hash is enough for them.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func newSecret() string { return rand.Text() + rand.Text() }
