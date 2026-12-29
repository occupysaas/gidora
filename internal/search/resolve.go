package search

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/worktime"
)

// Resolve all references of one kind together, even in a long IN list.
const projectLookup = `
 SELECT DISTINCT ON (v) v, p.id::text FROM unnest($2::text[]) v
 JOIN projects p ON p.id::text = v OR p.id = project_with_key(upper(v)) OR lower(p.name) = lower(v)
 WHERE p.id IN (SELECT visible_projects($1))
 ORDER BY v, (p.id::text = v) DESC, (p.id = project_with_key(upper(v))) DESC NULLS LAST, p.archived_at IS NOT NULL, p.id`

var issueLookup = `
 SELECT v, i.id::text FROM unnest($2::text[]) v
 JOIN issues i ON i.id = CASE WHEN v ~ '^[0-9]+$' AND pg_input_is_valid(v, 'bigint') THEN v::bigint END OR
   (v ~ '^[a-zA-Z][a-zA-Z0-9]*-[0-9]+$' AND i.project_id = project_with_key(upper(split_part(v,'-',1)))
     AND i.number = CASE WHEN pg_input_is_valid(split_part(v,'-',2), 'integer') THEN split_part(v,'-',2)::integer END)
 WHERE ` + access.VisibleIssue("i", "$1")

// People named on a visible issue may have left its project since. Only
// administrators can name someone else by email address, because others could
// use this to find out addresses.
var personLookup = `
 SELECT DISTINCT ON (v) v, u.account_id FROM unnest($2::text[]) v
 JOIN users u ON u.account_id = v OR lower(u.display_name) = lower(v) OR email_matches(u.email, v)
   AND (u.account_id = $1 OR EXISTS (SELECT 1 FROM users a WHERE a.account_id = $1 AND a.administrator))
 WHERE u.account_id IN (SELECT visible_users($1))
    OR u.account_id IN (SELECT unnest(ARRAY[i.assignee_account_id, i.reporter_account_id]) FROM issues i WHERE ` + access.VisibleIssue("i", "$1") + `)
 ORDER BY v, (u.account_id = v) DESC, (lower(u.display_name) = lower(v)) DESC, u.account_id`

// Recheck the viewer in the same snapshot as the membership query.
const groupLookup = `
 SELECT v, g.id::text FROM unnest($2::text[]) v
 JOIN groups g ON g.name = v
 WHERE EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator)`

// Sprints, components and versions of several projects can have the same name. Then all of them match,
// but an ID wins over names.
const sprintLookup = `
 SELECT v, s.id, s.id::text = v FROM unnest($2::text[]) v
 JOIN sprints s ON s.id::text = v OR lower(s.name) = lower(v)
 WHERE s.project_id IN (SELECT visible_projects($1))`

const componentLookup = `
 SELECT v, c.id, c.id::text = v FROM unnest($2::text[]) v
 JOIN components c ON c.id::text = v OR lower(c.name) = lower(v)
 WHERE c.project_id IN (SELECT visible_projects($1))`

const versionLookup = `
 SELECT v, x.id, x.id::text = v FROM unnest($2::text[]) v
 JOIN versions x ON x.id::text = v OR lower(x.name) = lower(v)
 WHERE x.project_id IN (SELECT visible_projects($1))`

// versionFunctions take projects, where 0 means all that the viewer sees, and return
// each with its versions. These have an order in a project, and archived ones don't count.
var versionFunctions = map[string]string{
	"releasedVersions":          "SELECT c.project, v.id" + functionVersions + "v.released",
	"unreleasedVersions":        "SELECT c.project, v.id" + functionVersions + "NOT v.released",
	"latestReleasedVersion":     "SELECT DISTINCT ON (c.project) c.project, v.id" + functionVersions + "v.released ORDER BY c.project, v.position DESC, v.id DESC",
	"earliestUnreleasedVersion": "SELECT DISTINCT ON (c.project) c.project, v.id" + functionVersions + "NOT v.released ORDER BY c.project, v.position, v.id",
}

const functionVersions = ` FROM (SELECT DISTINCT unnest($2::bigint[])) AS c(project)
 JOIN versions v ON c.project = 0 OR v.project_id = c.project
 WHERE v.project_id IN (SELECT visible_projects($1)) AND NOT v.archived AND `

// versionCall is a function with its argument, as the query has it.
type versionCall struct{ function, project string }

var levelLookup = `
 SELECT DISTINCT v,l.id,l.id::text=v FROM unnest($2::text[]) v
 JOIN security_levels l ON l.id::text=v OR lower(l.name)=lower(v)
 JOIN projects p ON p.security_scheme_id=l.scheme_id
 WHERE ` + access.VisibleLevel("$1")

// Choices of several contexts can have the same name too.
var optionLookup = `
 SELECT v.field, v.name, o.id, o.id::text = v.name FROM unnest($2::bigint[], $3::text[]) v(field, name)
 JOIN custom_options o ON o.field_id = v.field AND (o.id::text = v.name OR o.folded = lower(v.name))
 WHERE ` + fields.VisibleOption("$1") + ` ORDER BY o.id`

// choice is what a query says about a field with choices.
type choice struct {
	field int64
	text  string
}

const stateLookup = "SELECT id FROM sprints WHERE state = $2::text::sprint_state AND project_id IN (SELECT visible_projects($1))"

var sprintStates = map[string]string{"openSprints()": "active", "closedSprints()": "closed", "futureSprints()": "future"}

type references struct {
	levels, sprints, sprintFunctions map[string][]int64
	components, versions             map[string][]int64
	versionCalls                     map[versionCall][]int64
	custom                           map[jql.Field]fields.Field
	options                          map[choice][]int64
	projects, issues, people, groups map[string]string
	statuses                         []metadata.Status
	resolutions                      []metadata.Resolution
	types                            []metadata.Type
	priorities                       []metadata.Priority
	linkTypes                        []metadata.LinkType // only read for linkedIssues()
}

func (refs references) forField(field jql.Field) map[string]string {
	switch refs.custom[field].Kind {
	case "userpicker", "multiuserpicker":
		return refs.people
	}
	switch field {
	case "project":
		return refs.projects
	case "key", "parent":
		return refs.issues
	case "assignee", "reporter", "watcher", "voter", "worklogAuthor":
		return refs.people
	}
	return nil
}

func resolve(ctx context.Context, tx pgx.Tx, viewer string, q *jql.Query) (references, error) {
	refs := references{options: map[choice][]int64{}, levels: map[string][]int64{}, components: map[string][]int64{}, versions: map[string][]int64{}, versionCalls: map[versionCall][]int64{}, sprints: map[string][]int64{}, sprintFunctions: map[string][]int64{}, custom: q.Custom, projects: map[string]string{}, issues: map[string]string{}, people: map[string]string{}, groups: map[string]string{}}
	linked := false
	var collect func(*jql.Expr)
	collect = func(e *jql.Expr) {
		if e == nil {
			return
		}
		collect(e.Left)
		collect(e.Right)
		if f := q.Custom[e.Field]; f.Choices() && e.Values[0].Kind != jql.Empty {
			for _, v := range e.Values {
				refs.options[choice{f.ID, v.Text}] = nil
			}
		}
		for _, v := range e.Values {
			if e.Field == "level" && v.Kind != jql.Empty {
				refs.levels[v.Text] = nil
			}
			if e.Field == "component" && v.Kind != jql.Empty {
				refs.components[v.Text] = nil
			}
			if v.Kind == jql.Versions {
				refs.versionCalls[versionCall{v.Text, v.Project}] = nil
				if v.Project != "" {
					refs.projects[v.Project] = ""
				}
			} else if (e.Field == "fixVersion" || e.Field == "affectedVersion") && v.Kind != jql.Empty {
				refs.versions[v.Text] = nil
			}
			if e.Field != "sprint" || v.Kind == jql.Empty {
				continue
			}
			if v.Kind == jql.Sprints {
				refs.sprintFunctions[v.Text] = nil
			} else {
				refs.sprints[v.Text] = nil
			}
		}
		if group := refs.forField(e.Field); group != nil {
			values := e.Values
			if values[0].Kind == jql.LinkedIssues {
				values, linked = values[:1], true
			}
			for _, v := range values {
				if v.Kind == jql.MembersOf {
					refs.groups[v.Text] = ""
				} else if v.Kind != jql.Empty && v.Kind != jql.CurrentUser {
					group[v.Text] = ""
				}
			}
		}
	}
	collect(q.Where)
	for _, batch := range []struct {
		sql   string
		group map[string]string
	}{{projectLookup, refs.projects}, {issueLookup, refs.issues}, {personLookup, refs.people}, {groupLookup, refs.groups}} {
		if len(batch.group) == 0 {
			continue
		}
		values := slices.Collect(maps.Keys(batch.group))
		rows, err := tx.Query(ctx, batch.sql, viewer, values)
		if err != nil {
			return refs, err
		}
		var value, id string
		_, err = pgx.ForEachRow(rows, []any{&value, &id}, func() error { batch.group[value] = id; return nil })
		if err != nil {
			return refs, err
		}
	}
	if err := refs.findLists(ctx, tx, viewer); err != nil {
		return refs, err
	}
	err := refs.findOptions(ctx, tx, viewer)
	if err != nil {
		return refs, err
	}
	if refs.statuses, err = metadata.ReadStatuses(ctx, tx); err != nil {
		return refs, err
	}
	if refs.types, err = metadata.ReadTypes(ctx, tx, viewer); err != nil {
		return refs, err
	}
	if refs.priorities, err = metadata.ReadPriorities(ctx, tx, viewer); err != nil {
		return refs, err
	}
	if linked {
		if refs.linkTypes, err = metadata.ReadLinkTypes(ctx, tx, viewer); err != nil {
			return refs, err
		}
	}
	refs.resolutions, err = metadata.ReadResolutions(ctx, tx)
	return refs, err
}

func (refs references) findLists(ctx context.Context, tx pgx.Tx, viewer string) error {
	for name := range refs.sprintFunctions {
		rows, err := tx.Query(ctx, stateLookup, viewer, sprintStates[name])
		if err != nil {
			return err
		}
		if refs.sprintFunctions[name], err = pgx.CollectRows(rows, pgx.RowTo[int64]); err != nil {
			return err
		}
	}
	if err := refs.findVersions(ctx, tx, viewer); err != nil {
		return err
	}
	if err := lookupIDs(ctx, tx, viewer, versionLookup, refs.versions); err != nil {
		return err
	}
	if err := lookupIDs(ctx, tx, viewer, levelLookup, refs.levels); err != nil {
		return err
	}
	if err := lookupIDs(ctx, tx, viewer, componentLookup, refs.components); err != nil {
		return err
	}
	return lookupIDs(ctx, tx, viewer, sprintLookup, refs.sprints)
}

// findVersions asks once for each function, with the projects that the query names.
func (refs references) findVersions(ctx context.Context, tx pgx.Tx, viewer string) error {
	projects, calls := map[string][]int64{}, map[string]map[int64][]versionCall{}
	for call := range refs.versionCalls {
		var project int64
		if call.project != "" {
			var err error
			if project, err = strconv.ParseInt(refs.projects[call.project], 10, 64); err != nil {
				continue // inVersions says that it's unknown
			}
		}
		if calls[call.function] == nil {
			calls[call.function] = map[int64][]versionCall{}
		}
		projects[call.function] = append(projects[call.function], project)
		calls[call.function][project] = append(calls[call.function][project], call)
	}
	for function, ids := range projects {
		rows, err := tx.Query(ctx, versionFunctions[function], viewer, ids)
		if err != nil {
			return err
		}
		var project, id int64
		if _, err := pgx.ForEachRow(rows, []any{&project, &id}, func() error {
			for _, call := range calls[function][project] {
				refs.versionCalls[call] = append(refs.versionCalls[call], id)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (refs references) findOptions(ctx context.Context, tx pgx.Tx, viewer string) error {
	if len(refs.options) == 0 {
		return nil
	}
	var ids []int64
	var names []string
	for c := range refs.options {
		ids, names = append(ids, c.field), append(names, c.text)
	}
	rows, err := tx.Query(ctx, optionLookup, viewer, ids, names)
	if err != nil {
		return err
	}
	exact := map[choice]int64{}
	var c choice
	var id int64
	var byID bool
	_, err = pgx.ForEachRow(rows, []any{&c.field, &c.text, &id, &byID}, func() error {
		refs.options[c] = append(refs.options[c], id)
		if byID {
			exact[c] = id
		}
		return nil
	})
	for c, id := range exact {
		refs.options[c] = []int64{id}
	}
	return err
}

func lookupIDs(ctx context.Context, tx pgx.Tx, viewer, query string, found map[string][]int64) error {
	if len(found) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, query, viewer, slices.Collect(maps.Keys(found)))
	if err != nil {
		return err
	}
	exact := map[string]int64{}
	var value string
	var id int64
	var byID bool
	_, err = pgx.ForEachRow(rows, []any{&value, &id, &byID}, func() error {
		found[value] = append(found[value], id)
		if byID {
			exact[value] = id
		}
		return nil
	})
	for value, id := range exact {
		found[value] = []int64{id}
	}
	return err
}

// sprints returns the IDs of all sprints that e names.
func (b *builder) sprints(e *jql.Expr) ([]int64, error) {
	ids := []int64{}
	for _, v := range e.Values {
		found := b.refs.sprints[v.Text]
		if v.Kind == jql.Sprints {
			found = b.refs.sprintFunctions[v.Text]
		} else if len(found) == 0 {
			return nil, unknown(e.Field, v)
		}
		ids = append(ids, found...)
	}
	return ids, nil
}

// linked is SQL for the IDs of the issues that linkedIssues() stands for. Some can
// be hidden, so use it only to compare them with issues that the viewer sees.
func (b *builder) linked(e *jql.Expr) (string, error) {
	key, err := b.value(e.Field, e.Values[0])
	if err != nil {
		return "", err
	}
	outward, inward := "", ""
	if len(e.Values) > 1 {
		// Each description is the one on the page of the issue in the query.
		var from, to []int64
		for _, t := range b.refs.linkTypes {
			if strings.EqualFold(t.Outward, e.Values[1].Text) {
				from = append(from, t.ID)
			}
			if strings.EqualFold(t.Inward, e.Values[1].Text) {
				to = append(to, t.ID)
			}
		}
		if len(from)+len(to) == 0 {
			v := e.Values[1]
			return "", httpapi.Fail(400, fmt.Sprintf("line %d, column %d: unknown description of a link %q", v.Pos.Line, v.Pos.Column, v.Text))
		}
		outward = " AND l.type_id = ANY(" + b.bind(from) + "::bigint[])"
		inward = " AND l.type_id = ANY(" + b.bind(to) + "::bigint[])"
	}
	id := b.bind(key)
	return "SELECT l.destination_id FROM issue_links l WHERE l.source_id = " + id + outward +
		" UNION ALL SELECT l.source_id FROM issue_links l WHERE l.destination_id = " + id + inward, nil
}

func unknown(field jql.Field, v jql.Value) error {
	return httpapi.Fail(400, fmt.Sprintf("line %d, column %d: unknown or invalid value for %s", v.Pos.Line, v.Pos.Column, field))
}

func (b *builder) value(field jql.Field, v jql.Value) (any, error) {
	invalid := unknown(field, v)
	if v.Kind == jql.CurrentUser {
		return b.viewer, nil
	}
	if group := b.refs.forField(field); group != nil {
		id := group[v.Text]
		if id == "" {
			return nil, invalid
		}
		if field == "project" || field == "key" || field == "parent" {
			return strconv.ParseInt(id, 10, 64)
		}
		return id, nil
	}
	f := b.refs.custom[field]
	switch f.Kind {
	case "float":
		return v.Text, nil
	case "datepicker":
		field = "duedate"
	case "datetime":
		field = "created"
	}
	switch field {
	case "originalEstimate", "remainingEstimate", "timeSpent":
		seconds, _ := worktime.Parse(v.Text)
		return seconds, nil
	case "labels", "votes":
		return v.Text, nil
	case "created", "updated", "duedate", "worklogDate":
		date, ok := dateValue(b.now, v)
		if !ok {
			return nil, invalid
		}
		if field == "worklogDate" || field == "duedate" {
			date = date.Truncate(24 * time.Hour)
		}
		return date, nil
	case "status":
		if s, ok := metadata.FindStatus(b.refs.statuses, v.Text); ok {
			return s.ID, nil
		}
	case "type":
		t, ok := metadata.FindType(b.refs.types, v.Text, "")
		if !ok {
			t, ok = metadata.FindType(b.refs.types, "", v.Text)
		}
		if ok {
			return t.ID, nil
		}
	case "priority":
		p, ok := metadata.FindPriority(b.refs.priorities, v.Text, "")
		if !ok {
			p, ok = metadata.FindPriority(b.refs.priorities, "", v.Text)
		}
		if ok {
			// A smaller position is a higher priority.
			return -p.Position, nil
		}
	case "statusCategory":
		if c, ok := metadata.FindCategory(v.Text); ok {
			return string(c), nil
		}
	case "resolution":
		r, ok := metadata.FindResolution(b.refs.resolutions, v.Text, "")
		if !ok {
			r, ok = metadata.FindResolution(b.refs.resolutions, "", v.Text)
		}
		if ok {
			return r.ID, nil
		}
	}
	return nil, invalid
}

func dateValue(now time.Time, v jql.Value) (time.Time, bool) {
	if v.Kind == jql.StartOf {
		return startDate(now, v.Text)
	}
	if v.Kind == jql.Date {
		layout := time.DateOnly
		if strings.Contains(v.Text, " ") {
			layout += " 15:04"
		}
		d, err := time.Parse(layout, strings.ReplaceAll(v.Text, "/", "-"))
		return d, err == nil && d.Year() > 0
	}
	last := len(v.Text) - 1
	n, err := strconv.ParseInt(v.Text[:last], 10, 64)
	unit := map[byte]time.Duration{'w': 7 * 24 * time.Hour, 'd': 24 * time.Hour, 'h': time.Hour, 'm': time.Minute}[v.Text[last]]
	delta := time.Duration(n) * unit
	return now.Add(delta), err == nil && int64(delta/unit) == n
}

// startDate reads startOfDay() and its siblings in UTC. A week starts on Monday.
func startDate(now time.Time, name string) (time.Time, bool) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch name {
	case "startOfDay()":
		return day, true
	case "startOfWeek()":
		return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7)), true
	case "startOfMonth()":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), true
	case "startOfYear()":
		return time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}
