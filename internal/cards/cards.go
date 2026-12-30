// Package cards shows what registered programs have to say about an issue.
package cards

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

const (
	path     = "/rest/gidora/1/issue/{issueIdOrKey}/card"
	maxLines = 10
)

var errNoCard = httpapi.Fail(http.StatusNotFound, "This program has no card on the issue.")

// Routes adds reading all cards of an issue, and a program's changes to its own.
func Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+path+"s", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		cards, err := read(r, accounts.DB, u, "")
		if err != nil {
			return err
		}
		httpapi.JSON(w, http.StatusOK, api.IssueCards{Cards: cards})
		return nil
	}))
	mux.HandleFunc("GET "+path, accounts.Require(own(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		cards, err := read(r, accounts.DB, u, u.Program)
		if err != nil {
			return err
		}
		if len(cards) == 0 {
			return errNoCard
		}
		httpapi.JSON(w, http.StatusOK, cards[0])
		return nil
	})))
	mux.HandleFunc("PUT "+path, accounts.Require(own(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		in, err := httpapi.Read[api.CardDetails](w, r)
		if err != nil {
			return err
		}
		if bad := check(&in); len(bad) > 0 {
			return httpapi.Invalid(bad)
		}
		return change(w, r, accounts, u, func(tx pgx.Tx, issue int64) error {
			_, err := tx.Exec(r.Context(), `INSERT INTO program_cards(issue_id,client,title,state,lines,url) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(issue_id,client) DO UPDATE SET title=excluded.title,state=excluded.state,lines=excluded.lines,url=excluded.url,updated=now()`,
				issue, u.Program, in.Title, *in.State, *in.Lines, *in.Url)
			return err
		})
	})))
	mux.HandleFunc("DELETE "+path, accounts.Require(own(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		return change(w, r, accounts, u, func(tx pgx.Tx, issue int64) error {
			gone, err := tx.Exec(r.Context(), "DELETE FROM program_cards WHERE issue_id=$1 AND client=$2", issue, u.Program)
			if err == nil && gone.RowsAffected() == 0 {
				return errNoCard
			}
			return err
		})
	})))
}

// own refuses people, also with a token of their own: a card belongs to a program.
func own(next func(http.ResponseWriter, *http.Request, auth.User) error) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if u.Program == "" {
			return httpapi.Fail(http.StatusForbidden, "Use a program with permission to show cards.")
		}
		return next(w, r, u)
	}
}

func change(w http.ResponseWriter, r *http.Request, accounts *auth.Service, u auth.User, write func(tx pgx.Tx, issue int64) error) error {
	ctx := r.Context()
	issue, err := issues.Find(r, accounts.DB, u)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, accounts.DB, func(tx pgx.Tx) error {
		if err := u.LockProgram(ctx, tx, "send:gidora-cards"); err != nil {
			return err
		}
		// Whoever sees the issue may show a card on it, but not on an archived one.
		if _, err := access.RequireOnIssue(ctx, tx, u.AccountID, issue.ProjectID, issue.ID, access.BrowseProjects); err != nil {
			return err
		}
		return write(tx, issue.ID)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// read returns the cards of an issue by the names of their programs, or only one program's.
func read(r *http.Request, db *pgxpool.Pool, u auth.User, program string) ([]api.IssueCard, error) {
	issue, err := issues.Find(r, db, u)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(r.Context(), `SELECT a.id,a.name,c.title,c.state,c.lines,c.url,c.updated
 FROM program_cards c JOIN oauth_apps a ON a.id=c.client JOIN issues i ON i.id=c.issue_id
 WHERE i.id=$2 AND ($3='' OR a.id=$3) AND `+access.VisibleIssue("i", "$1")+` ORDER BY lower(a.name),a.id`, u.AccountID, issue.ID, program)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]api.IssueCard{}, rows, func(row pgx.CollectableRow) (api.IssueCard, error) {
		var c api.IssueCard
		var state, url string
		err := row.Scan(&c.ProgramId, &c.Program, &c.Title, &state, &c.Lines, &url, &c.Updated)
		if state != "" {
			c.State = (*api.IssueCardState)(&state)
		}
		if url != "" {
			c.Url = &url
		}
		c.Updated = c.Updated.UTC()
		return c, err
	})
}

// text tells whether s is one line of at most n characters.
func text(s string, n int) bool {
	return s != "" && utf8.RuneCountInString(s) <= n && strings.IndexFunc(s, unicode.IsControl) < 0
}

// check fills in what was left out, and returns what is wrong by field.
func check(in *api.CardDetails) map[string]string {
	bad := map[string]string{}
	in.Title = strings.TrimSpace(in.Title)
	if !text(in.Title, 255) {
		bad["title"] = "Enter a title of one line with at most 255 characters."
	}
	if in.State == nil {
		in.State = new(api.CardDetailsState)
	} else if !in.State.Valid() {
		bad["state"] = "Use good, inProgress, attention or problem."
	}
	if in.Url == nil {
		in.Url = new(string)
	} else if !issues.WebAddress(*in.Url) {
		bad["url"] = "Enter a complete address that starts with https:// or http://."
	}
	if in.Lines == nil {
		in.Lines = &[]api.CardLine{}
	}
	if len(*in.Lines) > maxLines {
		bad["lines"] = "Use at most 10 lines."
	}
	for _, line := range *in.Lines {
		if !text(line.Name, 100) || !text(line.Value, 255) {
			bad["lines"] = "Each line needs a name of at most 100 characters and a value of at most 255, without line breaks."
		}
	}
	return bad
}
