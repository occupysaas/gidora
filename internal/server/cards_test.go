package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
)

const cardBody = `{"title":"Invoice 4711","state":"attention","url":"https://books.example.org/4711","lines":[{"name":"Amount","value":"120 €"},{"name":"Due","value":"31 December"}]}`

// cardProgram returns a program with an account of its own that may show cards.
func cardProgram(s *site, admin *client, name string) (c *client, id, account string) {
	made := admin.want(201, "POST", appPrograms, strings.NewReplacer("Build server", name, `"write:jira-work"`, `"send:gidora-cards"`).Replace(ownProgram))
	id, account = made.at("id").(string), made.at("accountId").(string)
	return s.asProgram(s.ownToken(200, id, made.at("secret").(string))), id, account
}

func TestProgramCards(t *testing.T) {
	const card, cards = "/rest/gidora/1/issue/DEMO-1/card", "/rest/gidora/1/issue/DEMO-1/cards"
	s, ada, _, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Pay"))
	books, _, account := cardProgram(s, ada, "books")
	other, otherID, otherAccount := cardProgram(s, ada, "Archive")
	shown := func() string {
		var out []string
		for _, c := range ada.want(200, "GET", cards, "").at("cards").([]any) {
			c := c.(map[string]any)
			out = append(out, fmt.Sprint(c["program"], ": ", c["title"], " ", c["state"], " ", len(c["lines"].([]any))))
		}
		return strings.Join(out, ", ")
	}

	// A program that can't see the issue learns nothing, and a person has no card.
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		body := ""
		if method == "PUT" {
			body = cardBody
		}
		books.want(404, method, card, body)
		ada.want(403, method, card, body)
	}
	for _, a := range []string{account, otherAccount} {
		ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+a, "")
	}
	books.want(404, "GET", card, "")
	books.want(404, "DELETE", card, "")
	before := ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "updated")
	books.want(204, "PUT", card, cardBody)
	got := books.want(200, "GET", card, "")
	equal(t, "card", fmt.Sprint(got.at("program"), got.at("title"), got.at("state"), got.at("url"), got.at("lines", 0, "value")), "booksInvoice 4711attentionhttps://books.example.org/4711120 €")

	// Each program has one card, and knows only its own.
	other.want(404, "GET", card, "")
	other.want(204, "PUT", card, `{"title":"Kept"}`)
	equal(t, "cards", shown(), "Archive: Kept <nil> 0, books: Invoice 4711 attention 2")
	other.want(403, "GET", cards, "")
	noam.want(404, "GET", cards, "")
	books.want(204, "PUT", card, `{"title":"Paid","state":"good"}`)
	equal(t, "replaced", shown(), "Archive: Kept <nil> 0, books: Paid good 0")
	books.want(204, "DELETE", card, "")
	equal(t, "withdrawn", shown(), "Archive: Kept <nil> 0")
	equal(t, "time of the issue", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "updated"), before)

	// A program without the permission.
	plain := ada.want(201, "POST", appPrograms, ownProgram)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+plain.at("accountId").(string), "")
	s.asProgram(s.ownToken(200, plain.at("id").(string), plain.at("secret").(string))).want(403, "PUT", card, cardBody)

	// An archived issue stays as it is.
	ada.want(200, "PUT", "/rest/api/3/issue/archive", `{"issueIdsOrKeys":["DEMO-1"]}`)
	other.want(409, "PUT", card, cardBody)
	other.want(409, "DELETE", card, "")
	equal(t, "archived", shown(), "Archive: Kept <nil> 0")

	// What a program sent stays while it is off, and goes with it.
	body := strings.NewReplacer("Build server", "Archive", `"write:jira-work"`, `"send:gidora-cards"`, `"active":true`, `"active":false`).Replace(ownProgram)
	ada.want(200, "PUT", appPrograms+"/"+otherID, body)
	equal(t, "turned off", shown(), "Archive: Kept <nil> 0")
	ada.want(204, "DELETE", appPrograms+"/"+otherID, "")
	equal(t, "deleted", shown(), "")
}

func TestProgramCardLimits(t *testing.T) {
	const card = "/rest/gidora/1/issue/DEMO-1/card"
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Pay"))
	books, _, account := cardProgram(s, ada, "Books")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+account, "")
	line := `{"name":"` + strings.Repeat("ä", 100) + `","value":"` + strings.Repeat("ä", 255) + `"}`
	lines := func(n int) string { return strings.TrimSuffix(strings.Repeat(line+",", n), ",") }
	books.want(204, "PUT", card, `{"title":"`+strings.Repeat("ä", 255)+`","lines":[`+lines(10)+`]}`)
	for field, bodies := range map[string][]string{
		"title": {`{"title":" "}`, `{"title":"a\nb"}`, `{"title":"a\u0000"}`, `{"title":"` + strings.Repeat("ä", 256) + `"}`},
		"state": {`{"title":"a","state":"great"}`},
		"url":   {`{"title":"a","url":"javascript:alert(1)"}`, `{"title":"a","url":"/browse/DEMO-1"}`, `{"title":"a","url":"https://me:secret@example.org"}`},
		"lines": {`{"title":"a","lines":[` + lines(11) + `]}`, `{"title":"a","lines":[{"name":"","value":"b"}]}`, `{"title":"a","lines":[{"name":"a","value":"` + strings.Repeat("b", 256) + `"}]}`},
	} {
		for _, body := range bodies {
			if books.want(400, "PUT", card, body).at("errors", field) == nil {
				t.Errorf("%s isn't named for %.80s", field, body)
			}
		}
	}
}

// A card that was on its way when the program lost its access doesn't arrive.
func TestLockProgram(t *testing.T) {
	s, ada, _, _, _ := newIssueSite(t)
	_, id, account := cardProgram(s, ada, "Books")
	lock := func(scope string) error {
		return pgx.BeginFunc(t.Context(), s.db, func(tx pgx.Tx) error {
			u := auth.User{AccountID: account, Program: id}
			if err := tx.QueryRow(t.Context(), "SELECT id FROM oauth_grants WHERE account_id=$1", account).Scan(&u.GrantID); err != nil {
				return err
			}
			return u.LockProgram(t.Context(), tx, scope)
		})
	}
	equal(t, "with its scope", lock("send:gidora-cards"), nil)
	equal(t, "another scope", lock("send:gidora-development") != nil, true)
	ada.want(200, "PUT", appPrograms+"/"+id, ownProgram)
	equal(t, "after losing it", lock("send:gidora-cards") != nil, true)
}
