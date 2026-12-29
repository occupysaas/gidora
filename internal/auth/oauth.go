package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) delegated(r *http.Request, token string) (User, bool, error) {
	needed, digest := OAuthScope(r.Pattern), hashSecret(token)
	var u User
	var allowed bool
	err := s.DB.QueryRow(r.Context(), `SELECT `+Columns+`,g.client,g.id,t.scopes @> $2::text[]
 FROM oauth_tokens t JOIN oauth_grants g ON g.id=t.grant_id JOIN oauth_apps a ON a.id=g.client JOIN users u USING(account_id)
 WHERE t.digest=$1 AND t.kind='access' AND t.expires>now() AND g.touched>now()-interval '90 days' AND a.active AND u.active`,
		digest, strings.Fields(needed)).Scan(&u.AccountID, &u.Email, &u.DisplayName, &u.Administrator, &u.Active, &u.TimeZone, &u.Program, &u.GrantID, &allowed)
	if err == pgx.ErrNoRows {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	if needed == "" || needed == "closed" || !allowed {
		return User{}, false, httpapi.Fail(403, "This program does not have access to this operation.")
	}
	// Once a minute is exact enough, as for API tokens.
	_, err = s.DB.Exec(r.Context(), `UPDATE oauth_grants SET touched=greatest(touched,now()),last_used=now()
 WHERE id=(SELECT grant_id FROM oauth_tokens WHERE digest=$1) AND (last_used IS NULL OR last_used<now()-interval '1 minute')`, digest)
	return u, true, err
}

func singleValues(q url.Values) bool {
	for k, v := range q {
		if len(v) != 1 || strings.ContainsRune(v[0], 0) || !utf8.ValidString(v[0]) || !utf8.ValidString(k) {
			return false
		}
	}
	return true
}

func callbackURL(q url.Values, issuer, code, problem string) string {
	out := url.Values{"iss": {issuer}}
	if q.Has("state") {
		out.Set("state", q.Get("state"))
	}
	if problem != "" {
		out.Set("error", problem)
	} else {
		out.Set("code", code)
	}
	raw := q.Get("redirect_uri")
	if strings.Contains(raw, "?") {
		return raw + "&" + out.Encode()
	}
	return raw + "?" + out.Encode()
}

func (s *Service) consent(w http.ResponseWriter, r *http.Request, u User) error {
	in, err := httpapi.Read[api.ConsentRequest](w, r)
	if err != nil {
		return err
	}
	q, err := url.ParseQuery(in.Query)
	invalid := httpapi.Fail(400, "Check the authorization request.")
	if err != nil || !singleValues(q) || len(in.Query) > 8192 {
		return invalid
	}
	ctx := r.Context()
	id, redirect, challenge := q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge")
	requested := strings.Split(q.Get("scope"), " ")
	var out api.ConsentResult
	finish := func(code, problem string) { out.Location = new(callbackURL(q, s.Origin(r), code, problem)) }
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var active bool
		if err := tx.QueryRow(ctx, "SELECT active FROM users WHERE account_id=$1 FOR UPDATE", u.AccountID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return errSignIn
		}
		var p api.Program
		var revision string
		err := tx.QueryRow(ctx, "SELECT "+programColumns+",revision FROM oauth_apps WHERE id=$1 AND active FOR SHARE", id).Scan(append(programFields(&p), &revision)...)
		if err == pgx.ErrNoRows {
			return missingProgram
		}
		if err != nil {
			return err
		}
		if !acceptsRedirect(redirect, p.Redirects) {
			return invalid
		}
		decoded, err := base64.RawURLEncoding.DecodeString(challenge)
		switch {
		case q.Get("response_type") != "code":
			finish("", "unsupported_response_type")
			return nil
		case q.Get("code_challenge_method") != "S256" || len(challenge) != 43 || err != nil || len(decoded) != 32:
			finish("", "invalid_request")
			return nil
		case len(requested) > len(scopes) || duplicates(requested) || !subset(requested, p.Scopes):
			finish("", "invalid_scope")
			return nil
		}
		revision = base64.RawURLEncoding.EncodeToString(hashSecret(revision + "." + u.AccountID + "." + in.Query))
		var previous []string
		err = tx.QueryRow(ctx, `SELECT scopes FROM oauth_grants WHERE client=$1 AND account_id=$2 AND touched>now()-interval '90 days' FOR UPDATE`, id, u.AccountID).Scan(&previous)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		covered := subset(requested, previous)
		if in.Decision == nil {
			if !p.Confidential || !covered {
				out = api.ConsentResult{Name: &p.Name, Description: &p.Description, Redirect: &redirect, Scopes: &requested, Revision: &revision}
				return nil
			}
		} else {
			if in.Revision == nil || *in.Revision != revision {
				return invalid
			}
			if *in.Decision == "deny" {
				finish("", "access_denied")
				return nil
			}
			if *in.Decision != "allow" {
				return invalid
			}
		}
		// Replacing a grant must not bring expired tokens back to life.
		if !covered {
			if _, err = tx.Exec(ctx, "DELETE FROM oauth_grants WHERE account_id=$1 AND client=$2", u.AccountID, id); err != nil {
				return err
			}
		}
		var grant int64
		err = tx.QueryRow(ctx, `INSERT INTO oauth_grants(account_id,client,scopes)
 SELECT $1,$2,$3 WHERE $4 OR (SELECT count(*) FROM oauth_grants WHERE account_id=$1 AND touched>now()-interval '90 days')<50
 ON CONFLICT(account_id,client) DO UPDATE SET touched=now() RETURNING id`, u.AccountID, id, requested, covered).Scan(&grant)
		if err == pgx.ErrNoRows {
			return httpapi.Fail(400, "Withdraw a grant first.")
		}
		if err != nil {
			return err
		}
		code := "occ_" + newSecret()
		done, err := tx.Exec(ctx, `INSERT INTO oauth_tokens(digest,grant_id,kind,scopes,redirect,challenge,expires)
 SELECT $1,$2,'code',$3,$4,$5,now()+interval '1 minute'
 WHERE (SELECT count(*) FROM oauth_tokens WHERE grant_id=$2 AND kind='code' AND spent IS NULL AND expires>now())<10`, hashSecret(code), grant, requested, redirect, challenge)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return httpapi.Fail(429, "Too many outstanding codes.")
		}
		finish(code, "")
		return nil
	})
	if err == nil {
		httpapi.JSON(w, 200, out)
	}
	return err
}

var verifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

func (s *Service) exchange(w http.ResponseWriter, r *http.Request) error {
	fail := func(status int, reason string) error {
		if status == 401 {
			w.Header().Set("WWW-Authenticate", `Basic realm="OAuth"`)
		}
		httpapi.JSON(w, status, map[string]string{"error": reason})
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/x-www-form-urlencoded" || r.ParseForm() != nil || !singleValues(r.PostForm) {
		return fail(400, "invalid_request")
	}
	f := r.PostForm
	id, secret := f.Get("client_id"), f.Get("client_secret")
	basic := r.Header.Get("Authorization") != ""
	if basic {
		name, password, ok := r.BasicAuth()
		if !ok || f.Has("client_secret") || f.Has("client_id") && id != name {
			return fail(400, "invalid_request")
		}
		id, secret = name, password
	}
	if id == "" || len(id) > 100 || strings.ContainsRune(id, 0) || !utf8.ValidString(id) {
		return fail(401, "invalid_client")
	}
	ctx := r.Context()
	problem := "invalid_client"
	response := map[string]any{}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var hash, previous []byte
		var own *string
		var allowed []string
		err := tx.QueryRow(ctx, `SELECT secret_hash,CASE WHEN previous_until>now() THEN previous_hash END,own_account,scopes
 FROM oauth_apps WHERE id=$1 AND active FOR SHARE`, id).Scan(&hash, &previous, &own, &allowed)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if hash == nil {
			if basic || f.Has("client_secret") {
				return nil
			}
		} else if sent := hashSecret(secret); subtle.ConstantTimeCompare(hash, sent)|subtle.ConstantTimeCompare(previous, sent) != 1 {
			return nil
		}
		if r.URL.Path == "/oauth/revoke" {
			if f.Get("token") == "" {
				problem = "invalid_request"
				return nil
			}
			problem = ""
			// The program's own access isn't anybody's to withdraw, so only the token ends.
			if _, err = tx.Exec(ctx, `DELETE FROM oauth_tokens t USING oauth_grants g WHERE t.digest=$2 AND g.id=t.grant_id AND g.client=$1 AND g.account_id=$3`, id, hashSecret(f.Get("token")), own); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM oauth_grants WHERE client=$1 AND id=(SELECT grant_id FROM oauth_tokens WHERE digest=$2 AND kind IN ('access','refresh'))`, id, hashSecret(f.Get("token")))
			return err
		}
		kind, raw := "code", f.Get("code")
		switch f.Get("grant_type") {
		case "authorization_code":
		case "client_credentials":
			if own == nil {
				problem = "unauthorized_client"
				return nil
			}
			response, problem, err = ownAccess(ctx, tx, id, *own, allowed, f)
			return err
		case "refresh_token":
			kind, raw = "refresh", f.Get("refresh_token")
		default:
			problem = "unsupported_grant_type"
			return nil
		}
		problem = "invalid_grant"
		digest := hashSecret(raw)
		var grant int64
		var granted []string
		var redirect, challenge string
		var valid, spent, recent bool
		// Lock the grant first, as withdrawal does. A second statement sees
		// the committed spent marker even if another exchange just finished.
		err = tx.QueryRow(ctx, `SELECT g.id FROM oauth_grants g JOIN users u USING(account_id)
 WHERE g.client=$1 AND u.active AND g.touched>now()-interval '90 days'
 AND g.id=(SELECT grant_id FROM oauth_tokens WHERE digest=$2 AND kind=$3)
 FOR UPDATE OF g`, id, digest, kind).Scan(&grant)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT scopes,redirect,challenge,expires IS NULL OR expires>clock_timestamp(),
 spent IS NOT NULL,coalesce(spent>now()-interval '10 seconds',false)
 FROM oauth_tokens WHERE digest=$1 AND grant_id=$2 FOR UPDATE`, digest, grant).Scan(&granted, &redirect, &challenge, &valid, &spent, &recent)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if kind == "code" {
			v := f.Get("code_verifier")
			if redirect != f.Get("redirect_uri") || !verifierPattern.MatchString(v) || base64.RawURLEncoding.EncodeToString(hashSecret(v)) != challenge {
				return nil
			}
		}
		if spent {
			if kind == "code" || !recent {
				_, err = tx.Exec(ctx, "DELETE FROM oauth_grants WHERE id=$1", grant)
			}
			return err
		}
		if !valid {
			return nil
		}
		if kind == "refresh" && f.Has("scope") {
			asked := strings.Split(f.Get("scope"), " ")
			if len(asked) > len(scopes) || duplicates(asked) || !subset(asked, granted) {
				problem = "invalid_scope"
				return nil
			}
			granted = asked
		}
		var full bool
		if err = tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE spent IS NULL AND (expires IS NULL OR expires>now()))>=100 OR count(*)>=10000 FROM oauth_tokens WHERE grant_id=$1`, grant).Scan(&full); err != nil {
			return err
		}
		if full {
			problem = "temporarily_unavailable"
			return nil
		}
		access := "oat_" + newSecret()
		response = map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3600, "scope": strings.Join(granted, " ")}
		batch := &pgx.Batch{}
		batch.Queue("UPDATE oauth_tokens SET spent=clock_timestamp() WHERE digest=$1", digest)
		batch.Queue("UPDATE oauth_grants SET touched=greatest(touched,now()),last_used=greatest(last_used,now()) WHERE id=$1", grant)
		batch.Queue(`INSERT INTO oauth_tokens(digest,grant_id,kind,scopes,expires) VALUES($1,$2,'access',$3,now()+interval '1 hour')`, hashSecret(access), grant, granted)
		if slices.Contains(granted, "offline_access") {
			refresh := "ort_" + newSecret()
			response["refresh_token"] = refresh
			batch.Queue(`INSERT INTO oauth_tokens(digest,grant_id,kind,scopes) VALUES($1,$2,'refresh',$3)`, hashSecret(refresh), grant, granted)
		}
		problem = ""
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return err
	}
	if problem == "invalid_client" {
		if err := s.wrongSecret(w, r, nil); err == errTooMany {
			return fail(429, "temporarily_unavailable")
		} else if err != nil {
			return err
		}
		return fail(401, problem)
	}
	if problem != "" {
		return fail(400, problem)
	}
	httpapi.JSON(w, 200, response)
	return nil
}

// mostOwnTokens is how many access tokens a program has for its own account at one
// time. Jobs that each ask for one shouldn't get in each other's way.
const mostOwnTokens = 1000

// ownAccess gives a program access to its own account, as RFC 6749 describes in 4.4.
// There is no refresh token: the program can ask again at any time.
func ownAccess(ctx context.Context, tx pgx.Tx, id, account string, allowed []string, f url.Values) (map[string]any, string, error) {
	allowed = slices.DeleteFunc(slices.Clone(allowed), func(scope string) bool { return scope == "offline_access" })
	asked := allowed
	if f.Has("scope") {
		asked = strings.Split(f.Get("scope"), " ")
	}
	if len(asked) == 0 || len(asked) > len(scopes) || duplicates(asked) || !subset(asked, allowed) {
		return nil, "invalid_scope", nil
	}
	var grant int64
	err := tx.QueryRow(ctx, `INSERT INTO oauth_grants(account_id,client,scopes,last_used) VALUES($1,$2,$3,now())
 ON CONFLICT(account_id,client) DO UPDATE SET scopes=excluded.scopes,touched=greatest(oauth_grants.touched,now()),last_used=now() RETURNING id`, account, id, allowed).Scan(&grant)
	if err != nil {
		return nil, "", err
	}
	access := "oat_" + newSecret()
	done, err := tx.Exec(ctx, `INSERT INTO oauth_tokens(digest,grant_id,kind,scopes,expires) SELECT $1,$2,'access',$3,now()+interval '1 hour'
 WHERE (SELECT count(*) FROM oauth_tokens WHERE grant_id=$2 AND expires>now())<$4`, hashSecret(access), grant, asked, mostOwnTokens)
	if err != nil {
		return nil, "", err
	}
	if done.RowsAffected() == 0 {
		return nil, "temporarily_unavailable", nil
	}
	return map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3600, "scope": strings.Join(asked, " ")}, "", nil
}
