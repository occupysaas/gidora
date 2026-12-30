package search

import (
	"errors"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

func (s *service) matches(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.IssuesAndJQLQueries](w, r)
	if err != nil {
		return err
	}
	if in.IssueIds == nil || len(in.IssueIds) > 50 || len(in.Jqls) == 0 || len(in.Jqls) > 10 {
		return httpapi.Fail(400, "Send up to 50 issue IDs and 1 to 10 queries.")
	}
	for _, q := range in.Jqls {
		if strings.ContainsRune(q, 0) {
			return httpapi.Fail(400, "Invalid query.")
		}
	}
	out := make([]api.IssueMatchesForJQL, len(in.Jqls))
	ctx := r.Context()
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		catalog := jql.NewCatalog(all, u.Administrator)
		queries, together := parseTogether(catalog, in.Jqls)
		refs, err := resolve(ctx, tx, u.AccountID, together)
		if err != nil {
			return err
		}
		b := builder{viewer: u.AccountID, refs: refs, now: time.Now().UTC(), args: []any{in.IssueIds}}
		conditions := make([]string, len(out))
		for n, q := range queries {
			out[n] = api.IssueMatchesForJQL{Errors: []string{}, MatchedIssues: []int64{}}
			conditions[n] = "false"
			if q == nil {
				out[n].Errors = []string{"Invalid JQL."}
				continue
			}
			before := len(b.args)
			filter, err := b.expression(q.Where, false)
			var known *httpapi.Error
			if errors.As(err, &known) {
				out[n].Errors = []string{known.Message}
				b.args = b.args[:before]
				continue
			}
			if err != nil {
				return err
			}
			conditions[n] = "coalesce((" + filter + "),false)"
		}
		rows, err := tx.Query(ctx, "SELECT i.id,ARRAY["+strings.Join(conditions, ",")+"] FROM issues i WHERE "+access.VisibleIssue("i", "$1")+" AND "+access.Listed("i")+" AND i.id=ANY($2) ORDER BY i.id", append([]any{ownPlan, u.AccountID}, b.args...)...)
		if err != nil {
			return err
		}
		var id int64
		var flags []bool
		_, err = pgx.ForEachRow(rows, []any{&id, &flags}, func() error {
			for n, yes := range flags {
				if yes {
					out[n].MatchedIssues = append(out[n].MatchedIssues, id)
				}
			}
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.IssueMatches{Matches: out})
	return nil
}

// ownKey is SQL for the issue whose key, also a former one, is in $4.
const ownKey = "(SELECT issue_with_key(upper(split_part($4,'-',1)), CASE WHEN split_part($4,'-',2) ~ '^[0-9]{1,18}$' THEN split_part($4,'-',2)::bigint END))"

func (s *service) picker(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p := r.URL.Query()
	text, current, project, query := p.Get("query"), p.Get("currentIssueKey"), p.Get("currentProjectId"), p.Get("currentJQL")
	if strings.ContainsRune(text+current+project+query, 0) {
		return httpapi.Fail(400, "Invalid picker query.")
	}
	for _, key := range []string{"showSubTasks", "showSubTaskParent"} {
		if _, err := httpapi.Bool(p, key); err != nil {
			return err
		}
	}
	ctx := r.Context()
	found := []api.SuggestedIssue{}
	err := s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		q, err := jql.NewCatalog(all, u.Administrator).Parse(query)
		if err != nil {
			return httpapi.Fail(400, err.Error())
		}
		refs, err := resolve(ctx, tx, u.AccountID, q)
		if err != nil {
			return err
		}
		b := builder{viewer: u.AccountID, refs: refs, now: time.Now().UTC(), args: []any{text, 20, current, project}}
		filter, err := b.expression(q.Where, false)
		if err != nil {
			return err
		}
		if p.Get("showSubTasks") == "false" {
			filter = "(" + filter + ") AND t.level>=0"
		}
		if current != "" && p.Get("showSubTaskParent") == "false" {
			filter = "(" + filter + `) AND NOT EXISTS (
 SELECT FROM issues child JOIN issue_types kind ON kind.id=child.type_id
 WHERE kind.level=-1 AND child.parent_id=i.id AND child.id=` + ownKey + ` AND ` + access.VisibleIssue("child", "$1") + " AND " + access.Listed("child") + ")"
		}
		rows, err := tx.Query(ctx, `SELECT v.id,v.key,v.summary FROM (
 SELECT p.key||'-'||i.number AS key,i.* FROM issues i JOIN projects p ON p.id=i.project_id JOIN issue_types t ON t.id=i.type_id
 WHERE `+access.VisibleIssue("i", "$1")+" AND "+access.Listed("i")+`
 AND ($5::text='' OR p.id::text=$5)
 AND i.id IS DISTINCT FROM `+ownKey+`
 AND (`+filter+")"+issuesWith(text), append([]any{ownPlan, u.AccountID}, b.args...)...)
		if err != nil {
			return err
		}
		var id int64
		var key, summary string
		_, err = pgx.ForEachRow(rows, []any{&id, &key, &summary}, func() error {
			found = append(found, api.SuggestedIssue{Id: new(id), Key: new(key), KeyHtml: new(html.EscapeString(key)), SummaryText: new(summary), Summary: new(html.EscapeString(summary))})
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.IssuePickerSuggestions{Sections: &[]api.IssuePickerSuggestionsIssueType{{Id: new("current"), Issues: &found}}})
	return nil
}
