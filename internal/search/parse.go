package search

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

func (s *service) parse(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.JqlQueriesToParse](w, r)
	if err != nil {
		return err
	}
	mode := r.URL.Query().Get("validation")
	switch mode {
	case "", "strict", "warn", "none":
	default:
		return httpapi.Fail(400, "Choose strict, warn or none for validation.")
	}
	if len(in.Queries) == 0 || len(in.Queries) > 100 {
		return httpapi.Fail(400, "Send between 1 and 100 queries.")
	}
	out := api.ParsedJqlQueries{}
	ctx := r.Context()
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		catalog := jql.NewCatalog(all, u.Administrator)
		for _, query := range in.Queries {
			if query == "" {
				return httpapi.Fail(400, "Each query needs at least one character.")
			}
			q, err := catalog.Parse(query)
			if err != nil {
				return httpapi.Fail(400, err.Error())
			}
			result := api.ParsedJqlQuery{Query: query}
			if mode != "none" {
				_, _, err = compile(ctx, tx, u.AccountID, time.Now().UTC(), q)
				var invalid *httpapi.Error
				if err != nil {
					if mode != "warn" || !errors.As(err, &invalid) {
						return err
					}
					result.Warnings = &[]string{invalid.Message}
				}
			}
			result.Structure, err = structure(q)
			if err != nil {
				return err
			}
			out.Queries = append(out.Queries, result)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func structure(q *jql.Query) (*api.JqlQuery, error) {
	out := &api.JqlQuery{}
	if q.Where != nil {
		// Encode the recursive union once rather than once per level.
		data, err := json.Marshal(clause(q.Where))
		if err != nil {
			return nil, err
		}
		out.Where = &api.JqlQueryClause{}
		if err := json.Unmarshal(data, out.Where); err != nil {
			return nil, err
		}
	}
	if len(q.OrderBy) > 0 {
		order := &api.JqlQueryOrderByClause{}
		for _, s := range q.OrderBy {
			direction := api.Asc
			if s.Desc {
				direction = api.Desc
			}
			order.Fields = append(order.Fields, api.JqlQueryOrderByClauseElement{Field: api.JqlQueryField{Name: string(s.Field)}, Direction: &direction})
		}
		out.OrderBy = order
	}
	return out, nil
}

func clause(e *jql.Expr) any {
	op := strings.ToLower(string(e.Op))
	if e.Right != nil {
		var children []any
		if e.Left != nil {
			children = append(children, clause(e.Left))
		}
		children = append(children, clause(e.Right))
		return map[string]any{"operator": op, "clauses": children}
	}
	var values []any
	for _, v := range e.Values {
		switch v.Kind {
		case jql.Empty:
			values = append(values, api.KeywordOperand{Keyword: "empty"})
		case jql.MembersOf:
			values = append(values, api.FunctionOperand{Function: "membersOf", Arguments: []string{v.Text}})
		case jql.LinkedIssues:
			arguments := []string{}
			for _, v := range e.Values {
				arguments = append(arguments, v.Text)
			}
			values = append(values, api.FunctionOperand{Function: "linkedIssues", Arguments: arguments})
		case jql.CurrentUser:
			values = append(values, api.FunctionOperand{Function: "currentUser", Arguments: []string{}})
		case jql.Versions:
			arguments := []string{}
			if v.Project != "" {
				arguments = append(arguments, v.Project)
			}
			values = append(values, api.FunctionOperand{Function: v.Text, Arguments: arguments})
		case jql.Sprints, jql.StartOf:
			values = append(values, api.FunctionOperand{Function: strings.TrimSuffix(v.Text, "()"), Arguments: []string{}})
		default:
			values = append(values, api.ValueOperand{Value: v.Text})
		}
	}
	operand := values[0]
	if (e.Op == jql.In || e.Op == jql.NotIn) && e.Values[0].Kind != jql.MembersOf && e.Values[0].Kind != jql.LinkedIssues {
		operand = map[string]any{"values": values}
	}
	if e.Op == jql.NotMatch {
		op = "~="
	}
	return map[string]any{"field": api.JqlQueryField{Name: string(e.Field)}, "operator": op, "operand": operand}
}
