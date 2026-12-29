package search

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/metadata"
)

// What each field holds. Functions and fields with the same type fit together, so a
// parent has its own: linkedIssues() is only for issues themselves.
var fieldTypes = map[jql.Field]string{
	"project": "project", "key": "issue", "parent": "parent", "type": "issuetype", "status": "status", "statusCategory": "statusCategory",
	"priority": "priority", "resolution": "resolution", "assignee": "user", "reporter": "user", "watcher": "user", "voter": "user", "votes": "number",
	"timeSpent": "number", "originalEstimate": "number", "remainingEstimate": "number", "worklogDate": "date", "worklogAuthor": "user",
	"level": "securitylevel", "component": "component", "fixVersion": "version", "affectedVersion": "version", "labels": "string", "sprint": "sprint", "attachments": "attachment",
	"created": "datetime", "updated": "datetime", "duedate": "date", "summary": "string", "description": "string", "text": "string",
}

// reference lists what the parser accepts from this person.
func (s *service) reference(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if r.Method == "POST" {
		if _, err := httpapi.Read[api.SearchAutoCompleteFilter](w, r); err != nil {
			return err
		}
	}
	all, err := fields.List(r.Context(), s.DB, nil)
	if err != nil {
		return err
	}
	catalog := jql.NewCatalog(all, u.Administrator)
	names, functions := []api.FieldReferenceData{}, []api.FunctionReferenceData{}
	for _, n := range catalog.Names() {
		out := api.FieldReferenceData{
			Value: &n.Text, DisplayName: &n.Text, Operators: &[]string{}, Types: &[]string{fieldTypes[n.Field]},
			Auto:       new(api.FieldReferenceDataAuto(strconv.FormatBool(suggestable(n.Field, n.Custom)))),
			Orderable:  new(api.FieldReferenceDataOrderable(strconv.FormatBool(catalog.Orderable(n.Field)))),
			Searchable: new(api.FieldReferenceDataSearchableTrue),
		}
		if n.Custom.ID != 0 {
			schema := n.Custom.Schema()
			if schema.Items != nil {
				schema.Type = schema.Items
			}
			out.Cfid = new(string(n.Field))
			out.DisplayName = new(n.Custom.Name + " - " + *out.Cfid)
			out.Types = &[]string{*schema.Type}
		}
		for _, op := range catalog.Operators(n.Field) {
			*out.Operators = append(*out.Operators, strings.ToLower(string(op)))
		}
		names = append(names, out)
	}
	for _, f := range catalog.Functions() {
		functions = append(functions, api.FunctionReferenceData{
			Value: new(f.Name + "()"), DisplayName: new(f.Name + "()"), Types: &[]string{fieldTypes[f.Of]},
			IsList: new(api.FunctionReferenceDataIsList(strconv.FormatBool(f.List))),
		})
	}
	var words []string
	for _, word := range jql.Reserved {
		words = append(words, strings.ToLower(word))
	}
	httpapi.JSON(w, 200, api.JQLReferenceData{VisibleFieldNames: &names, VisibleFunctionNames: &functions, JqlReservedWords: &words})
	return nil
}

// Every statement below returns names and values for the viewer, $1, that contain
// the text $2, up to the limit $3. What is archived finds nothing, so it isn't offered. They repeat the conditions of the lookups in
// resolve.go: a value is offered only to someone who could search for it.
//
// A value is the name, unless a search for the name would find something else or
// a query in one line can't contain it. Then it's the ID.

const projectSuggestions = `
 SELECT p.name || ' (' || p.key || ')', p.key FROM projects p
 WHERE p.id IN (SELECT visible_projects($1)) AND p.archived_at IS NULL AND
   (strpos(lower(p.name), lower($2)) > 0 OR strpos(lower(p.key), lower($2)) > 0 OR p.id = project_with_key(upper($2)))
 ORDER BY lower(p.key) = lower($2) DESC, lower(p.name), p.id LIMIT $3`

// issuesWith adds the rest, which depends on the text.
var issueSuggestions = `
 SELECT v.key || ' ' || v.summary, v.key FROM (SELECT p.key || '-' || i.number AS key, i.* FROM issues i
   JOIN projects p ON p.id = i.project_id WHERE ` + access.VisibleIssue("i", "$1") + ` AND ` + access.Listed("i")

// A former key of the project works too, and so does the whole former key of an
// issue that moved. The parentheses around SELECT make PostgreSQL look up each key
// once, and not again for each issue.
const formerKey = `($2 ~ '-' AND v.project_id = (SELECT project_with_key(upper(split_part($2, '-', 1)))) AND starts_with(v.number::text, split_part($2, '-', 2))
   OR v.id = (SELECT issue_with_key(upper(split_part($2, '-', 1)), CASE WHEN $2 ~ '^[a-zA-Z][a-zA-Z0-9]*-[0-9]{1,9}$' THEN split_part($2, '-', 2)::integer END)))`

// Digits can be in the number of any issue, and an index of three characters
// doesn't help with fewer.
var needsAllIssues = regexp.MustCompile(`^([0-9]*( |$)|.{0,2}$)`)

// issuesWith ends a query for issues i, with their project p, whose key and
// summary contain text, which is also $2. It adds a condition on i and
// closes the query as v. An exact key comes first, and then what changed last.
func issuesWith(text string) string {
	const first = ` ORDER BY v.key = upper($2) DESC, starts_with(v.key, upper($2)) DESC, v.updated_at DESC, v.id DESC LIMIT $3`
	switch {
	case text == "":
		return `) v WHERE $2 = '' ORDER BY v.updated_at DESC, v.id DESC LIMIT $3`
	case needsAllIssues.MatchString(text):
		return `) v WHERE strpos(lower(v.key || ' ' || v.summary), lower($2)) > 0 OR ` + formerKey + first
	}
	// The text is in the summary, which has an index if the database has pg_trgm, or
	// it starts in the key. Then its part before a space and final digits is in the
	// project's key, which leaves few projects to look through.
	return ` AND i.id IN (
   SELECT s.id FROM issues s WHERE lower(s.summary) LIKE '%' || replace(replace(replace(lower($2), '\', '\\'), '%', '\%'), '_', '\_') || '%'
   UNION SELECT s.id FROM projects k JOIN issues s ON s.project_id = k.id
     WHERE strpos(lower(k.key || '-'), regexp_replace(split_part(lower($2), ' ', 1), '[0-9]+$', '')) > 0
       AND strpos(lower(k.key || '-' || s.number || ' ' || s.summary), lower($2)) > 0
   UNION SELECT v.id FROM issues v WHERE ` + formerKey + `)) v` + first
}

var personSuggestions = `
 WITH known AS (SELECT u.account_id, u.display_name, u.email FROM users u
   WHERE u.account_id IN (SELECT visible_users($1))
      OR u.account_id IN (SELECT unnest(ARRAY[i.assignee_account_id, i.reporter_account_id]) FROM issues i WHERE ` + access.VisibleIssue("i", "$1") + `)
 ), found AS (SELECT * FROM known k
   WHERE strpos(lower(k.display_name), lower($2)) > 0 OR strpos(k.email::text, lower($2)) > 0
     AND (k.account_id = $1 OR EXISTS (SELECT 1 FROM users a WHERE a.account_id = $1 AND a.administrator))
   ORDER BY lower(k.display_name), k.account_id LIMIT $3
 ), shared AS (
   SELECT f.account_id FROM found f JOIN known o ON lower(o.display_name) = lower(f.display_name) AND o.account_id <> f.account_id
   UNION SELECT f.account_id FROM found f JOIN known o ON o.account_id = f.display_name AND o.account_id <> f.account_id
 )
 SELECT display_name || CASE WHEN s.account_id IS NULL THEN '' ELSE ' (' || account_id || ')' END,
   CASE WHEN s.account_id IS NOT NULL OR display_name ~ '[\r\n]' THEN account_id ELSE display_name END
 FROM found LEFT JOIN shared s USING (account_id) ORDER BY lower(display_name), account_id`

var labelSuggestions = `
 SELECT label, label FROM (SELECT DISTINCT unnest(i.labels) AS label FROM issues i WHERE ` + access.VisibleIssue("i", "$1") + ` AND ` + access.Listed("i") + `) l
 WHERE strpos(lower(label), lower($2)) > 0 ORDER BY lower(label), label LIMIT $3`

// listSuggestions takes a query for the id, name and place of what the viewer
// can see. A name finds everything that has it, so it's offered once.
func listSuggestions(known string) string {
	return ` WITH known AS (` + known + `), found AS (
   SELECT DISTINCT ON (lower(value)) * FROM (SELECT k.*, CASE WHEN k.name ~ '[\r\n]'
     OR EXISTS (SELECT 1 FROM known o WHERE o.id <> k.id AND o.id::text = k.name) THEN k.id::text ELSE k.name END AS value
     FROM known k WHERE strpos(lower(k.name), lower($2)) > 0) v
   ORDER BY lower(value), place, id)
 SELECT name, value FROM found ORDER BY place, lower(name), id LIMIT $3`
}

// Open sprints come first, and then the newest.
var sprintSuggestions = listSuggestions(`SELECT s.id, s.name,
   ARRAY[CASE s.state WHEN 'active' THEN 0 WHEN 'future' THEN 1 ELSE 2 END, -s.id] AS place
   FROM sprints s WHERE s.project_id IN (SELECT visible_projects($1)) AND s.project_id NOT IN (SELECT id FROM projects WHERE archived_at IS NOT NULL)`)

var componentSuggestions = listSuggestions(`SELECT c.id, c.name, 0 AS place FROM components c WHERE c.project_id IN (SELECT visible_projects($1)) AND c.project_id NOT IN (SELECT id FROM projects WHERE archived_at IS NOT NULL)`)

// Those to come are first, then what was released last, and archived ones are last.
var versionSuggestions = listSuggestions(`SELECT v.id, v.name,
   ARRAY[CASE WHEN v.archived THEN 2 WHEN v.released THEN 1 ELSE 0 END, CASE WHEN v.released THEN -v.position ELSE v.position END] AS place
   FROM versions v WHERE v.project_id IN (SELECT visible_projects($1)) AND v.project_id NOT IN (SELECT id FROM projects WHERE archived_at IS NOT NULL)`)

var levelSuggestions = listSuggestions(`SELECT DISTINCT l.id, l.name, 0 AS place FROM security_levels l
   JOIN projects p ON p.security_scheme_id = l.scheme_id WHERE ` + access.VisibleLevel("$1"))

// Forms no longer offer a disabled choice, so it's known only through an issue.
var optionSuggestions = listSuggestions(`SELECT o.id, o.value AS name, o.position AS place FROM custom_options o
   WHERE o.field_id = $4 AND (NOT o.disabled AND o.context_id IN (SELECT visible_contexts($1)) OR ` + fields.OnVisibleIssue("$1") + `)`)

var suggestionLookups = map[jql.Field]string{
	"project": projectSuggestions, "key": issueSuggestions, "parent": issueSuggestions, "labels": labelSuggestions, "sprint": sprintSuggestions, "level": levelSuggestions, "component": componentSuggestions,
	"fixVersion": versionSuggestions, "affectedVersion": versionSuggestions,
	"assignee": personSuggestions, "reporter": personSuggestions, "watcher": personSuggestions, "voter": personSuggestions, "worklogAuthor": personSuggestions,
}

func suggestionLookup(field jql.Field, custom fields.Field) string {
	switch {
	case custom.Choices():
		return optionSuggestions
	case custom.Kind == "userpicker" || custom.Kind == "multiuserpicker":
		return personSuggestions
	}
	return suggestionLookups[field]
}

func suggestable(field jql.Field, custom fields.Field) bool {
	switch field {
	case "type", "status", "statusCategory", "priority", "resolution":
		return true
	}
	return suggestionLookup(field, custom) != ""
}

// sharedValues returns the values that viewer can also list elsewhere.
func sharedValues(ctx context.Context, tx pgx.Tx, viewer string, field jql.Field) ([]metadata.Entry, error) {
	switch field {
	case "type":
		all, err := metadata.ReadTypes(ctx, tx, viewer)
		var out []metadata.Entry
		for _, t := range all {
			out = append(out, t.Entry)
		}
		return out, err
	case "priority":
		all, err := metadata.ReadPriorities(ctx, tx, viewer)
		var out []metadata.Entry
		for _, p := range all {
			out = append(out, p.Entry)
		}
		return out, err
	case "resolution":
		all, err := metadata.ReadResolutions(ctx, tx)
		var out []metadata.Entry
		for _, r := range all {
			out = append(out, r.Entry)
		}
		return out, err
	case "statusCategory":
		var out []metadata.Entry
		for _, c := range metadata.Categories {
			out = append(out, metadata.Entry{Name: *c.API("").Name})
		}
		return out, nil
	case "status":
		all, err := metadata.ReadStatuses(ctx, tx)
		var out []metadata.Entry
		for _, s := range all {
			out = append(out, s.Entry)
		}
		return out, err
	}
	return nil, nil
}

const maxTyped = 255

func (s *service) suggestions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return httpapi.Fail(400, "Invalid query parameters.")
	}
	if q.Has("predicateName") || q.Has("predicateValue") {
		return httpapi.Fail(400, "Searching the history isn't supported, so there are no predicates.")
	}
	typed := q.Get("fieldValue")
	if utf8.RuneCountInString(typed) > maxTyped || !utf8.ValidString(typed) || strings.ContainsRune(typed, 0) {
		return httpapi.Fail(400, "fieldValue can have at most 255 characters of text.")
	}
	_, limit, err := httpapi.Page(q, 15, 50)
	if err != nil {
		return err
	}
	results := []api.AutoCompleteSuggestion{}
	add := func(name, value string) {
		results = append(results, api.AutoCompleteSuggestion{DisplayName: new(highlight(name, typed)), Value: &value})
	}
	ctx := r.Context()
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		catalog := jql.NewCatalog(all, u.Administrator)
		field, ok := catalog.Find(q.Get("fieldName"))
		if !ok {
			return httpapi.Fail(400, "fieldName must name one field.")
		}
		custom := catalog.Custom(field)
		if lookup := suggestionLookup(field, custom); lookup != "" {
			if lookup == issueSuggestions {
				lookup += issuesWith(typed)
			}
			args := []any{ownPlan, u.AccountID, typed, limit}
			if custom.Choices() {
				args = append(args, custom.ID)
			}
			rows, err := tx.Query(ctx, lookup, args...)
			if err != nil {
				return err
			}
			var name, value string
			_, err = pgx.ForEachRow(rows, []any{&name, &value}, func() error { add(name, value); return nil })
			return err
		}
		entries, err := sharedValues(ctx, tx, u.AccountID, field)
		for _, e := range entries {
			if len(results) < int(limit) && strings.Contains(strings.ToLower(e.Name), strings.ToLower(typed)) {
				add(e.Name, entryValue(entries, e))
			}
		}
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.AutoCompleteSuggestions{Results: &results})
	return nil
}

// entryValue returns the name, or the ID if a search for the name wouldn't find e.
func entryValue(all []metadata.Entry, e metadata.Entry) string {
	id := strconv.Itoa(e.ID)
	for _, other := range all {
		if other.ID != e.ID && strconv.Itoa(other.ID) == e.Name {
			return id
		}
	}
	if strings.ContainsAny(e.Name, "\r\n") {
		return id
	}
	return e.Name
}

// highlight returns HTML, as documented, with the first place where text
// contains part in bold.
func highlight(text, part string) string {
	all, n := []rune(text), utf8.RuneCountInString(part)
	for i := 0; n > 0 && i+n <= len(all); i++ {
		if match := string(all[i : i+n]); strings.EqualFold(match, part) {
			return html.EscapeString(string(all[:i])) + "<b>" + html.EscapeString(match) + "</b>" + html.EscapeString(string(all[i+n:]))
		}
	}
	return html.EscapeString(text)
}
