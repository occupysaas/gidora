// Package issues stores issues and answers the issue operations.
package issues

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/components"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/rules"
	"github.com/occupysaas/gidora/internal/versions"
	"github.com/occupysaas/gidora/internal/worktime"
)

// Service answers the issue operations.
type Service struct {
	DB       *pgxpool.Pool
	Auth     *auth.Service
	Projects *projects.Service
	// Deleting tells webhooks about an issue before it is gone. It can be nil.
	Deleting func(r *http.Request, tx pgx.Tx, u auth.User, issueID int64) error
	// Comments returns the "comment" field of these issues for viewer. It can be nil.
	Comments func(r *http.Request, db metadata.Querier, viewer auth.User, issueIDs []int64) (map[int64]map[string]any, error)
}

// Routes adds the issue operations.
func (s *Service) Routes(mux *http.ServeMux) {
	const one = "/rest/api/3/issue/{issueIdOrKey}"
	const meta = "/rest/api/3/issue/createmeta/{projectIdOrKey}/issuetypes"
	mux.HandleFunc("POST /rest/api/3/issue", s.Auth.Require(s.create))
	mux.HandleFunc("PUT /rest/api/3/issue/archive", s.Auth.Require(s.archiveIssues))
	mux.HandleFunc("PUT /rest/api/3/issue/unarchive", s.Auth.Require(s.archiveIssues))
	mux.HandleFunc("GET /rest/gidora/1/project/{projectIdOrKey}/archived-issues", s.Auth.Require(s.archivedIssues))
	mux.HandleFunc("GET "+one, s.Auth.Require(s.get))
	mux.HandleFunc("PUT "+one, s.Auth.Require(s.edit))
	mux.HandleFunc("DELETE "+one, s.Auth.Require(s.remove))
	mux.HandleFunc("PUT "+one+"/assignee", s.Auth.Require(s.assign))
	mux.HandleFunc("POST "+one+"/notify", s.Auth.Require(s.tell))
	mux.HandleFunc("GET "+one+"/editmeta", s.Auth.Require(s.editMeta))
	mux.HandleFunc("POST "+one+"/changelog/list", s.Auth.Require(s.changesByID))
	mux.HandleFunc("POST /rest/api/3/changelog/bulkfetch", s.Auth.Require(s.bulkChanges))
	mux.HandleFunc("GET "+one+"/changelog", s.Auth.Require(s.history))
	mux.HandleFunc("GET /rest/api/3/field", s.Auth.Require(s.fields))
	mux.HandleFunc("GET /rest/api/3/label", s.Auth.Require(s.labels))
	mux.HandleFunc("GET /rest/api/2/issue/createmeta", s.Auth.Require(s.createMetaAll))
	mux.HandleFunc("GET "+meta, s.Auth.Require(s.createMetaTypes))
	mux.HandleFunc("GET "+meta+"/{issueTypeId}", s.Auth.Require(s.createMetaFields))
}

type issue struct {
	original, remaining                *int64
	spent                              int64
	id, projectID, rank                int64
	parent                             *int64 // also one that the viewer can't see, so only parentsOf shows it
	inBacklog                          bool   // only for a board without sprints
	hasSprints                         bool   // whether the board has any
	sprint                             *int64
	sprintName                         string
	leftOut                            bool // of a backlog below sprints
	number                             int
	projectKey, projectName            string
	kind                               metadata.Type
	offered                            []metadata.Type // what a save can choose from
	priority                           metadata.Priority
	priorities                         []metadata.Priority // what the project offers
	status                             metadata.Status
	resolution                         metadata.Entry // without an ID when there is none
	chosen                             *reference     // the resolution that a move sent
	level, levelName, levelDescription string
	summary                            string
	description                        json.RawMessage // nil when there is none
	assignee                           *string
	reporter                           string
	labels, watchers, voters           []string
	components                         []components.Component // only read for a save, like the next line
	versions, fixVersions              []versions.Version
	listSteps                          []listStep
	automatic                          bool // the request asks for the default assignee
	due                                *time.Time
	created, updated                   time.Time
	archived                           archive
}

func (i issue) key() string { return fmt.Sprintf("%s-%d", i.projectKey, i.number) }

func selfLink(origin string, id int64) string {
	return fmt.Sprintf("%s/rest/api/3/issue/%d", origin, id)
}

var errNotFound = httpapi.Fail(http.StatusNotFound, "The issue was not found.")

// Page holds a batch of visible issues for rendering after the read transaction ends.
type Page []issue

func (p Page) ID(index int) int64 { return p[index].id }

func (s *Service) WritePage(r *http.Request, viewer auth.User, page Page, requested []string, all []fields.Field) ([]map[string]any, error) {
	if len(requested) == 0 {
		out := make([]map[string]any, len(page))
		for n, i := range page {
			out[n] = map[string]any{"id": strconv.FormatInt(i.id, 10)}
		}
		return out, nil
	}
	wanted := readFieldFilter(url.Values{"fields": requested})
	wanted.custom = all
	return s.write(r, viewer, page, wanted)
}

// List returns the issues that viewer can see, also archived ones. A list that
// people look through needs access.Listed too. rest continues the WHERE clause,
// and its own arguments start at $2.
func List(ctx context.Context, db metadata.Querier, viewer auth.User, rest string, args ...any) (Page, error) {
	rows, err := db.Query(ctx, `SELECT i.id, i.rank, i.in_backlog, EXISTS (SELECT 1 FROM sprints s WHERE s.project_id = i.project_id), i.sprint_id,
			coalesce((SELECT s.name FROM sprints s WHERE s.id = i.sprint_id), ''), `+leftOut+`, i.project_id, i.number, p.key, p.name, i.type_id, pr.id, pr.name, pr.description, pr.colour, pr.icon, pr.position, pr.id IS NOT DISTINCT FROM (SELECT default_priority_id FROM priority_schemes WHERE id = 1),
			st.id, st.name, st.description, st.category::text, i.summary, i.description, i.assignee_account_id, i.reporter_account_id, i.labels, i.due_date, i.created_at, i.updated_at, watcher_ids(i.id, i.project_id), `+access.VoterIDs(false)+`, coalesce(l.id::text,''),coalesce(l.name,''),coalesce(l.description,''),
			coalesce(re.id, 0), coalesce(re.name, ''), coalesce(re.description, ''), t.name, t.description, t.avatar_id, t.level, i.parent_id, i.original_estimate, i.remaining_estimate, `+worktime.Spent+`,
			coalesce(p.archived_at, i.archived_at), coalesce(CASE WHEN p.archived_at IS NULL THEN i.archived_by ELSE p.archived_by END, ''), i.archived_at IS NOT NULL, p.archived_at IS NOT NULL
		FROM issues i JOIN issue_types t ON t.id = i.type_id JOIN priorities pr ON pr.id = i.priority_id JOIN projects p ON p.id = i.project_id JOIN statuses st ON st.id = i.status_id LEFT JOIN security_levels l ON l.id=i.level_id
			LEFT JOIN issue_resolutions ir ON ir.issue_id = i.id LEFT JOIN resolutions re ON re.id = ir.resolution_id
		WHERE `+access.VisibleIssue("i", "$1")+` `+rest, append([]any{viewer.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (i issue, err error) {
		err = row.Scan(&i.id, &i.rank, &i.inBacklog, &i.hasSprints, &i.sprint, &i.sprintName, &i.leftOut, &i.projectID, &i.number, &i.projectKey, &i.projectName, &i.kind.ID,
			&i.priority.ID, &i.priority.Name, &i.priority.Description, &i.priority.Colour, &i.priority.Icon, &i.priority.Position, &i.priority.Default,
			&i.status.ID, &i.status.Name, &i.status.Description, &i.status.Category, &i.summary, &i.description, &i.assignee, &i.reporter, &i.labels, &i.due, &i.created, &i.updated, &i.watchers, &i.voters, &i.level, &i.levelName, &i.levelDescription,
			&i.resolution.ID, &i.resolution.Name, &i.resolution.Description, &i.kind.Name, &i.kind.Description, &i.kind.Icon, &i.kind.Level, &i.parent, &i.original, &i.remaining, &i.spent,
			&i.archived.at, &i.archived.by, &i.archived.issue, &i.archived.project)
		return i, err
	})
}

// ProjectPage resumes after the last rank and ID, even if that issue was deleted.
// Write the page with WriteBoard, after the transaction if db is one.
func ProjectPage(r *http.Request, db metadata.Querier, viewer auth.User, projectID int64, size int32, place Place) (Page, string, error) {
	var rank, id int64
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, "", httpapi.Fail(http.StatusBadRequest, "Invalid board query.")
	}
	if q.Has("nextPageToken") {
		token := q.Get("nextPageToken")
		left, right, _ := strings.Cut(token, ".")
		rank, _ = strconv.ParseInt(left, 10, 64)
		id, _ = strconv.ParseInt(right, 10, 64)
		if len(q["nextPageToken"]) != 1 || rank <= 0 || id <= 0 || fmt.Sprintf("%d.%d", rank, id) != token {
			return nil, "", httpapi.Fail(http.StatusBadRequest, "Use the nextPageToken from the previous page.")
		}
	}
	filter, arg, err := place.filter(r.Context(), db, viewer, projectID)
	if err != nil {
		return nil, "", err
	}
	args := []any{projectID, arg, rank, id, size + 1, place.Statuses}
	filter += " AND ($7::bigint[] IS NULL OR i.status_id = ANY($7))"
	if place.Issue != 0 {
		filter += " AND i.id = $8"
		args = append(args, place.Issue)
	}
	if place.Filter != nil {
		and, more, err := place.Filter(len(args))
		if err != nil {
			return nil, "", err
		}
		filter += and
		args = append(args, more...)
	}
	found, err := List(r.Context(), db, viewer, "AND i.project_id = $2 AND "+access.InProject("i")+" AND (i.rank, i.id) > ($4, $5)"+filter+" ORDER BY i.rank, i.id LIMIT $6", args...)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(found) > int(size) {
		found = found[:size]
		last := found[size-1]
		next = fmt.Sprintf("%d.%d", last.rank, last.id)
	}
	return found, next, nil
}

// ProjectCount uses the same location and visibility as ProjectPage.
func ProjectCount(ctx context.Context, db metadata.Querier, viewer auth.User, project int64, place Place) (int64, error) {
	where, arg, err := place.filter(ctx, db, viewer, project)
	if err != nil {
		return 0, err
	}
	args := []any{viewer.AccountID, project, arg}
	if place.Filter != nil {
		and, more, err := place.Filter(2)
		if err != nil {
			return 0, err
		}
		where += and
		args = append(args, more...)
	}
	rows, err := db.Query(ctx, `SELECT count(*) FROM issues i JOIN projects p ON p.id=i.project_id
		JOIN statuses st ON st.id = i.status_id WHERE i.project_id = $2 AND `+access.VisibleIssue("i", "$1")+" AND "+access.InProject("i")+where, args...)
	if err != nil {
		return 0, err
	}
	return pgx.CollectOneRow(rows, pgx.RowTo[int64])
}

// WriteBoard returns the issues with the fields that r asks for.
func (s *Service) WriteBoard(r *http.Request, viewer auth.User, page Page) ([]map[string]any, error) {
	return s.write(r, viewer, page, readFieldFilter(r.URL.Query()))
}

var keyPattern = regexp.MustCompile(`^([A-Z][A-Z0-9]*)-([0-9]{1,9})$`)

// find returns the issue that r names, by ID or by key in any case. A key with
// the project's former key works too, and so does one from before the issue moved.
func find(r *http.Request, db metadata.Querier, viewer auth.User) (issue, error) {
	return findNamed(r.Context(), db, viewer, r.PathValue("issueIdOrKey"))
}

func findNamed(ctx context.Context, db metadata.Querier, viewer auth.User, idOrKey string) (issue, error) {
	rest, args := "AND i.id = $2", []any(nil)
	if parts := keyPattern.FindStringSubmatch(strings.ToUpper(idOrKey)); parts != nil {
		number, _ := strconv.Atoi(parts[2])
		rest, args = "AND i.id = issue_with_key($2, $3)", []any{parts[1], number}
	} else if id, err := strconv.ParseInt(idOrKey, 10, 64); err == nil {
		args = []any{id}
	} else {
		return issue{}, errNotFound
	}
	found, err := List(ctx, db, viewer, rest, args...)
	if err != nil {
		return issue{}, err
	}
	if len(found) == 0 {
		return issue{}, errNotFound
	}
	return found[0], nil
}

// Ref is what other packages need to know about an issue.
type Ref struct {
	ID, ProjectID int64
	Grants        access.Grants // set by FindToChange
}

// Find is find for other packages.
func Find(r *http.Request, db metadata.Querier, viewer auth.User) (Ref, error) {
	i, err := find(r, db, viewer)
	return Ref{ID: i.id, ProjectID: i.projectID}, err
}

// FindToChange locks the issue, and refuses viewers who can't change it. It also
// locks those of groups, by name or ID, that the viewer is in.
func FindToChange(r *http.Request, tx pgx.Tx, viewer auth.User, need access.Permission, groups ...string) (Ref, error) {
	i, grants, err := writable(r, tx, viewer, need, groups...)
	return Ref{i.id, i.projectID, grants}, err
}

// TimeFormat is how the published examples write times, and clients depend on it.
const TimeFormat = "2006-01-02T15:04:05.000-0700"

// ProjectOf returns the ID of the project of the issue with this ID or key, if
// viewer can see it.
func (s *Service) ProjectOf(ctx context.Context, viewer auth.User, idOrKey string) (int64, error) {
	i, err := s.Named(ctx, viewer, idOrKey)
	return i.ProjectID, err
}

// Named returns the issue with this ID or key, if viewer can see it.
func (s *Service) Named(ctx context.Context, viewer auth.User, idOrKey string) (Ref, error) {
	i, err := findNamed(ctx, s.DB, viewer, idOrKey)
	return Ref{ID: i.id, ProjectID: i.projectID}, err
}

// write returns issues in the API's format, with only the wanted fields.
func (s *Service) write(r *http.Request, viewer auth.User, found []issue, wanted fieldFilter) ([]map[string]any, error) {
	return s.writeFrom(r, s.DB, viewer, found, wanted)
}

// Read returns an issue in the API's format with all its fields, or nil if viewer
// can't see it.
func (s *Service) Read(r *http.Request, db metadata.Querier, viewer auth.User, id int64) (map[string]any, error) {
	found, err := List(r.Context(), db, viewer, "AND i.id = $2", id)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	out, err := s.writeFrom(r, db, viewer, found, readFieldFilter(nil))
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func (s *Service) writeFrom(r *http.Request, db metadata.Querier, viewer auth.User, found []issue, wanted fieldFilter) ([]map[string]any, error) {
	origin := s.Auth.Origin(r)
	ids := map[string]bool{}
	for _, i := range found {
		ids[i.reporter] = true
		if i.assignee != nil {
			ids[*i.assignee] = true
		}
	}
	var comments map[int64]map[string]any
	if wanted.has("comment") {
		var err error
		if comments, err = s.commentFields(r, db, viewer, found); err != nil {
			return nil, err
		}
	}
	files := map[int64][]Attachment{}
	if wanted.has("attachment") {
		all, err := Attachments(r.Context(), db, viewer, "AND a.issue_id = ANY($2) ORDER BY a.id", idsOf(found))
		if err != nil {
			return nil, err
		}
		for _, a := range all {
			files[a.IssueID] = append(files[a.IssueID], a)
			ids[a.Author] = true
		}
	}
	var linked []link
	if wanted.has("issuelinks") {
		var err error
		if linked, err = links(r.Context(), db, viewer, "l.source_id = ANY($1) OR l.destination_id = ANY($1)", idsOf(found)); err != nil {
			return nil, err
		}
	}
	var parents map[int64]issue
	if wanted.has("parent") {
		var err error
		if parents, err = parentsOf(r.Context(), db, viewer, found); err != nil {
			return nil, err
		}
	}
	var inComponents map[int64][]components.Component
	if wanted.has("components") {
		var err error
		if inComponents, err = componentsOf(r.Context(), db, viewer, found); err != nil {
			return nil, err
		}
	}
	var inVersions map[int64]issueVersions
	if wanted.has("versions") || wanted.has("fixVersions") {
		var err error
		if inVersions, err = versionsOf(r.Context(), db, viewer, found); err != nil {
			return nil, err
		}
	}
	var subtasks map[int64][]issue
	if wanted.has("subtasks") {
		var err error
		if subtasks, err = subtasksOf(r.Context(), db, viewer, found); err != nil {
			return nil, err
		}
	}
	custom, data, err := customPage(r.Context(), db, viewer.AccountID, found, wanted, ids)
	if err != nil {
		return nil, err
	}
	people, err := auth.ReadUsers(r.Context(), db, slices.Collect(maps.Keys(ids)))
	if err != nil {
		return nil, err
	}
	sprints := map[int64][]Sprint{}
	if wanted.has("sprint") || wanted.has("closedSprints") {
		if sprints, err = sprintsOf(r.Context(), db, viewer, found); err != nil {
			return nil, err
		}
	}
	person := func(id string) *api.User {
		user := people[id].API(origin, viewer)
		return &user
	}
	out := make([]map[string]any, len(found))
	for n, i := range found {
		created, updated := i.created.UTC().Format(TimeFormat), i.updated.UTC().Format(TimeFormat)
		project := projects.Link(origin, i.projectID, i.projectKey, i.projectName)
		kind := i.kind.API(origin)
		status := i.status.API(origin)
		priority := metadata.PriorityAPI(i.priority, origin)
		fields := api.IssueFields{
			Security: i.security(origin), Summary: &i.summary, Project: &project, Issuetype: &kind, Status: &status, Priority: &priority,
			Resolution: metadata.ResolutionAPI(i.resolution, origin), Reporter: person(i.reporter), Labels: &i.labels,
			Created: &created, Updated: &updated, ClosedSprints: &[]api.Sprint{}, Issuelinks: linkEnds(linked, i.id, origin), Subtasks: &[]api.LinkedIssue{},
			Timetracking: i.tracking(), Timeoriginalestimate: i.original, Timeestimate: i.remaining, Timespent: &i.spent,
			Votes:      new(i.voteSummary(origin, viewer)),
			Components: componentsAPI(inComponents[i.id], origin),
			Versions:   versionsAPI(inVersions[i.id].affected, origin), FixVersions: versionsAPI(inVersions[i.id].fixing, origin),
		}
		if i.parent != nil {
			if parent, seen := parents[*i.parent]; seen {
				fields.Parent = new(parent.linked(origin))
			}
		}
		for _, sub := range subtasks[i.id] {
			*fields.Subtasks = append(*fields.Subtasks, sub.linked(origin))
		}
		for _, sprint := range sprints[i.id] {
			if out := sprint.API(origin); sprint.State == api.SprintStateClosed {
				*fields.ClosedSprints = append(*fields.ClosedSprints, out)
			} else {
				fields.Sprint = &out
			}
		}
		fields.Set("watches", i.watchSummary(origin, viewer))
		fields.Set("comment", comments[i.id])
		attached := []map[string]any{}
		for _, a := range files[i.id] {
			attached = append(attached, a.API(origin, person(a.Author)))
		}
		fields.Set("attachment", attached)
		if i.assignee != nil {
			fields.Assignee = person(*i.assignee)
		}
		if i.due != nil {
			day := i.due.Format(time.DateOnly)
			fields.Duedate = &day
		}
		if i.description != nil {
			fields.Description = &api.RichTextDocument{}
			if err := json.Unmarshal(i.description, fields.Description); err != nil {
				return nil, err
			}
		}
		picked, err := wanted.pick(fields)
		if err != nil {
			return nil, err
		}
		for _, f := range custom {
			picked[f.Key()], err = data[i.id].render(f, origin, person)
			if err != nil {
				return nil, err
			}
		}
		out[n] = map[string]any{"id": strconv.FormatInt(i.id, 10), "key": i.key(), "self": selfLink(origin, i.id), "fields": picked}
	}
	return out, nil
}

// fieldFilter is the fields parameter: names, *all or *navigable, and names
// after a minus to leave out.
type fieldFilter struct {
	custom         []fields.Field
	all            bool
	include, leave map[string]bool
}

func readFieldFilter(q url.Values) fieldFilter {
	f := fieldFilter{include: map[string]bool{}, leave: map[string]bool{}}
	for _, name := range strings.Split(strings.Join(q["fields"], ","), ",") {
		name = strings.TrimSpace(name)
		if left, ok := strings.CutPrefix(name, "-"); ok {
			f.leave[left] = true
		} else if strings.HasPrefix(name, "*") {
			f.all = true
		} else if name != "" {
			f.include[name] = true
		}
	}
	f.all = f.all || len(f.include) == 0
	return f
}

func (f fieldFilter) pick(fields api.IssueFields) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	// The generated code leaves these out when they are empty. The contract
	// has them as null, so clients can tell "nobody" from "not asked for".
	for _, name := range []string{"assignee", "description", "duedate", "resolution", "sprint", "security"} {
		if out[name] == nil {
			out[name] = json.RawMessage("null")
		}
	}
	maps.DeleteFunc(out, func(name string, _ json.RawMessage) bool {
		return !f.has(name)
	})
	return out, nil
}

func (f fieldFilter) has(name string) bool { return !f.leave[name] && (f.all || f.include[name]) }

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.reply(w, r, u, i)
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, u auth.User, i issue) error {
	out, err := s.write(r, u, []issue{i}, readFieldFilter(r.URL.Query()))
	if err != nil {
		return err
	}
	screen, err := fields.Form(r.Context(), s.DB, u.AccountID, i.projectID, i.kind.ID, "", "view")
	if err != nil {
		return err
	}
	place := i.location()
	if i.archived.issue {
		place = ""
	}
	properties := map[string]any{"inBacklog": place == "Backlog", "listed": place != "", "screen": screen}
	if i.archived.at != nil {
		if properties["archive"], err = s.archiveInfo(r, u, i); err != nil {
			return err
		}
	}
	out[0]["properties"] = properties
	httpapi.JSON(w, http.StatusOK, out[0])
	return nil
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[input](w, r)
	if err != nil {
		return err
	}
	created, err := s.createOne(r, u, in)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, created)
	return nil
}

func (s *Service) createOne(r *http.Request, u auth.User, in input) (api.CreatedIssue, error) {
	var ref struct {
		ID  json.RawMessage `json:"id"`
		Key string          `json:"key"`
	}
	_ = json.Unmarshal(in.Fields["project"], &ref) // a bad value finds no project
	idOrKey := strings.Trim(string(ref.ID), `"`)
	if idOrKey == "" {
		idOrKey = ref.Key
	}
	errs := map[string]string{}
	project, err := s.Projects.Find(r.Context(), u, idOrKey)
	var known *httpapi.Error
	if errors.As(err, &known) {
		if idOrKey != "" {
			return api.CreatedIssue{}, err
		}
		errs["project"] = "Choose a project."
	} else if err != nil {
		return api.CreatedIssue{}, err
	}
	delete(in.Fields, "project")
	var sprintID int64
	if raw, sent := in.Fields["sprint"]; sent {
		if json.Unmarshal(raw, &sprintID) != nil || sprintID <= 0 {
			errs["sprint"] = "Choose a sprint by ID."
		}
		delete(in.Fields, "sprint")
	}

	linked, err := in.takeLinks()
	if err != nil {
		return api.CreatedIssue{}, err
	}
	parent, err := in.takeParent()
	if err != nil {
		return api.CreatedIssue{}, err
	}
	i := issue{
		projectID: project.ID, projectKey: project.Key,
		reporter: u.AccountID, labels: []string{},
	}
	// Without a project, a type or priority that u knows is not the mistake.
	if i.offered = project.Types; i.offered == nil {
		if i.offered, err = metadata.ReadTypes(r.Context(), s.DB, u.AccountID); err != nil {
			return api.CreatedIssue{}, err
		}
	}
	if i.priorities = project.Priorities; i.priorities == nil {
		if i.priorities, err = metadata.ReadPriorities(r.Context(), s.DB, u.AccountID); err != nil {
			return api.CreatedIssue{}, err
		}
	}
	custom := map[string]json.RawMessage{}
	maps.Copy(errs, i.apply(in, custom))
	if i.summary == "" && errs["summary"] == "" {
		errs["summary"] = "Enter a summary."
	}
	if i.kind.ID == 0 && errs["issuetype"] == "" {
		errs["issuetype"] = badType
	}
	if err := invalid(errs); err != nil {
		return api.CreatedIssue{}, err
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := lockLinkProjects(r.Context(), tx, u, i.projectID, linked); err != nil {
			return err
		}
		grants, err := access.Require(r.Context(), tx, u.AccountID, i.projectID, access.CreateIssues)
		if err != nil {
			return err
		}
		if (in.Fields["timetracking"] != nil || in.Update["timetracking"] != nil) && !grants.Can(access.EditIssues) {
			return httpapi.Fail(403, "You cannot edit estimates.")
		}
		if err := lockNewLinks(r.Context(), tx, u, grants, linked); err != nil {
			return err
		}
		if sprintID != 0 {
			if !grants.Can(access.ScheduleIssues) {
				return access.Forbidden
			}
			sprint, _, err := (Place{Sprint: sprintID}).target(r.Context(), tx, u, i.projectID)
			if errors.Is(err, errClosedSprint) {
				return httpapi.Invalid(map[string]string{"sprint": errClosedSprint.Message})
			}
			if err != nil {
				return err
			}
			i.sprint = &sprint.ID
		}
		if _, err := fields.LockScreens(r.Context(), tx); err != nil {
			return err
		}
		if err := lockWorkflow(r.Context(), tx, u, i.projectID); err != nil {
			return err
		}
		if err := i.readOffered(r.Context(), tx, u); err != nil {
			return err
		}
		if err := i.readPriorities(r.Context(), tx, u); err != nil {
			return err
		}
		// The project may have stopped offering them since.
		var still bool
		if i.kind, still = metadata.FindType(i.offered, strconv.Itoa(i.kind.ID), ""); !still {
			return httpapi.Invalid(map[string]string{"issuetype": badType})
		}
		if i.priority.ID == 0 {
			i.priority = metadata.FirstPriority(i.priorities)
		} else if p, ok := metadata.FindPriority(i.priorities, strconv.Itoa(i.priority.ID), ""); ok {
			i.priority = p
		} else {
			return httpapi.Invalid(map[string]string{"priority": "Choose a priority."})
		}
		if _, err := i.settleParent(r.Context(), tx, u, issue{}, parent); err != nil {
			return err
		}
		if err := i.addDefaults(r.Context(), tx, u, custom); err != nil {
			return err
		}
		// It has no files yet, so this refuses every picture.
		if err := CheckPictures(r.Context(), tx, u, 0, "description", i.description, nil); err != nil {
			return err
		}
		wrong, err := i.checkPeople(r.Context(), tx, issue{reporter: u.AccountID}, u.AccountID, grants, in.assigns())
		if err != nil {
			return err
		}
		if err := invalid(wrong); err != nil {
			return err
		}
		if err := i.inheritLevel(r.Context(), tx, u, in); err != nil {
			return err
		}
		if err := i.checkSecurity(r.Context(), tx, u.AccountID, grants, issue{}, in); err != nil {
			return err
		}
		if err := i.settleComponents(r.Context(), tx, u); err != nil {
			return err
		}
		if err := i.settleVersions(r.Context(), tx, u); err != nil {
			return err
		}
		// After the level, which decides who can have the issue, and before the
		// screen, which can require an assignee.
		if i.automatic || !in.assigns() {
			if err := i.assignByComponent(r.Context(), tx, u); err != nil {
				return err
			}
		}
		if err := i.checkScreen(r.Context(), tx, u, in, custom, issue{}); err != nil {
			return err
		}
		moves, err := available(r.Context(), tx, u, i, true)
		if err != nil {
			return err
		}
		if len(moves) != 1 {
			return httpapi.Fail(409, "Missing initial transition.")
		}
		i.status = moves[0].target
		changed, err := i.readCustom(r.Context(), tx, u, custom, customKeys(moves[0].actions))
		if err != nil {
			return err
		}
		if err := i.act(r.Context(), tx, u, moves[0].actions, &changed); err != nil {
			return err
		}
		// This locks the project, so two new issues can't get one number.
		err = tx.QueryRow(r.Context(), "UPDATE projects SET last_issue_number = last_issue_number + 1 WHERE id = $1 AND deleted_at IS NULL AND id IN (SELECT visible_projects($2)) RETURNING last_issue_number",
			i.projectID, u.AccountID).Scan(&i.number)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Invalid(map[string]string{"project": "Choose a project."})
		}
		if err != nil {
			return err
		}
		if err := i.settleResolution(r.Context(), tx); err != nil {
			return err
		}
		err = tx.QueryRow(r.Context(), `INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, description,
				assignee_account_id, reporter_account_id, labels, due_date, rank, level_id, sprint_id, parent_id, original_estimate, remaining_estimate)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, nullif($14::text,'')::bigint, $15, $16, $17, $18
			WHERE $1 IN (SELECT visible_projects($13)) RETURNING id`,
			i.projectID, i.number, i.kind.ID, i.status.ID, i.priority.ID, i.summary, i.description, i.assignee, i.reporter, i.labels, i.due, InitialRank(i.number), u.AccountID, i.level, i.sprint, i.parent, i.original, i.remaining).Scan(&i.id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Invalid(map[string]string{"project": "Choose a project."})
		}
		if err != nil {
			return err
		}
		if err := i.joinFamily(r.Context(), tx, u); err != nil {
			return err
		}
		if err := i.saveResolution(r.Context(), tx); err != nil {
			return err
		}
		if _, err = i.saveCustom(r.Context(), tx, u, changed); err != nil {
			return err
		}
		// Like everything else that a new issue starts with, these are no change to it.
		if _, err := i.saveComponents(r.Context(), tx, nil); err != nil {
			return err
		}
		if _, err := i.saveVersions(r.Context(), tx, issue{}); err != nil {
			return err
		}
		if _, err := i.saveLinks(r.Context(), tx, u, linked); err != nil {
			return err
		}
		mentioned := i.mentioned(issue{}, changed)
		if err := i.autoWatch(r.Context(), tx, u, issue{}, mentioned); err != nil {
			return err
		}
		if err := events.Queue(r.Context(), tx, events.Event{Kind: events.IssueCreated, Actor: u.AccountID, Issue: i.id}); err != nil {
			return err
		}
		return notifications.Send(r.Context(), tx, u.AccountID, i.id, notifications.Event{Created: true, Assignee: deref(i.assignee), Mentioned: mentioned})
	})
	if err != nil {
		return api.CreatedIssue{}, err
	}
	return api.CreatedIssue{Id: new(strconv.FormatInt(i.id, 10)), Key: new(i.key()), Self: new(selfLink(s.Auth.Origin(r), i.id))}, nil
}

func (s *Service) edit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[input](w, r)
	if err != nil {
		return err
	}
	if err := s.change(r, u, in); err != nil {
		return err
	}
	if r.URL.Query().Get("returnIssue") == "true" {
		r.URL.RawQuery = "" // the documented parameters don't include fields
		if err := s.get(w, r, u); !errors.Is(err, errNotFound) {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) assign(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return err
	}
	accountID, ok := body["accountId"]
	if !ok {
		return httpapi.Fail(http.StatusBadRequest, "accountId is missing. Use null to assign nobody.")
	}
	value := json.RawMessage("null")
	if !isNull(accountID) {
		value = json.RawMessage(`{"accountId":` + string(accountID) + `}`)
	}
	if err := s.change(r, u, input{assignment: true, Fields: map[string]json.RawMessage{"assignee": value}}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// beginner is a database pool, or a transaction that this becomes a part of.
type beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

// change edits the issue that r names. The lock keeps two people who change
// different fields at once from undoing each other.
func (s *Service) change(r *http.Request, u auth.User, in input) error {
	return s.changeIn(r, s.DB, u, in)
}

func (s *Service) changeIn(r *http.Request, db beginner, u auth.User, in input) error {
	var linked []newLink
	var parent *string
	if in.transition == "" {
		var err error
		if linked, err = in.takeLinks(); err != nil {
			return err
		}
		if parent, err = in.takeParent(); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(r.Context(), db, func(tx pgx.Tx) error {
		need := access.EditIssues
		if in.transition != "" {
			need = access.TransitionIssues
		} else if len(in.Fields)+len(in.Update) == 1 && in.assigns() && parent == nil {
			need = access.AssignIssues
		}
		var groups []string
		if in.comment != nil {
			groups = in.comment.Visibility.Groups()
		}
		if len(linked) > 0 {
			i, err := find(r, tx, u)
			if err != nil {
				return err
			}
			if err := lockLinkProjects(r.Context(), tx, u, i.projectID, linked); err != nil {
				return err
			}
		}
		before, grants, err := writable(r, tx, u, need, groups...)
		if err != nil {
			return err
		}
		if (in.Fields["timetracking"] != nil || in.Update["timetracking"] != nil) && !grants.Can(access.EditIssues) {
			return httpapi.Fail(403, "You cannot edit estimates.")
		}
		if err := lockNewLinks(r.Context(), tx, u, grants, linked); err != nil {
			return err
		}
		all, err := componentsOf(r.Context(), tx, u, []issue{before})
		if err != nil {
			return err
		}
		before.components = all[before.id]
		has, err := versionsOf(r.Context(), tx, u, []issue{before})
		if err != nil {
			return err
		}
		before.versions, before.fixVersions = has[before.id].affected, has[before.id].fixing
		i := before
		var limits Limits
		var actions []rules.Action
		if in.transition != "" {
			all, err := available(r.Context(), tx, u, before, false)
			if err != nil {
				return err
			}
			n := slices.IndexFunc(all, func(s move) bool { return s.id == in.transition })
			if n < 0 {
				return httpapi.Invalid(map[string]string{"transition": "Choose an available transition."})
			}
			in.screen, actions = all[n].screen, all[n].actions
			if in.screen == "" && len(in.Fields)+len(in.Update) > 0 {
				return httpapi.Invalid(map[string]string{"transition": "This move does not accept field changes."})
			}
			if in.assigns() && !grants.Can(access.AssignIssues) {
				return httpapi.Invalid(map[string]string{"assignee": "You cannot assign this issue."})
			}
			if (in.Fields["reporter"] != nil || in.Update["reporter"] != nil) && !grants.Can(access.ModifyReporter) {
				return httpapi.Invalid(map[string]string{"reporter": "You cannot change the reporter."})
			}
			in.canComment = grants.Can(access.AddComments)
			if in.comment != nil {
				if !in.canComment {
					return httpapi.Invalid(map[string]string{"comment": "You cannot comment on this issue."})
				}
				if limits, err = in.comment.Visibility.Limits(r.Context(), tx, u, i.projectID, "comment"); err != nil {
					return err
				}
			}
			i.status = all[n].target
			i.inBacklog = i.inBacklog && i.follows() // a sub-task stays with its parent
		}
		i.labels = slices.Clone(before.labels)
		// This lock comes first, and checkScreen would take it too late.
		if _, err := fields.LockScreens(r.Context(), tx); err != nil {
			return err
		}
		if in.Fields["issuetype"] != nil || in.Update["issuetype"] != nil {
			if err := i.readOffered(r.Context(), tx, u); err != nil {
				return err
			}
		}
		if err := i.readPriorities(r.Context(), tx, u); err != nil {
			return err
		}
		// The project may have stopped offering its priority since.
		if p, ok := metadata.FindPriority(i.priorities, strconv.Itoa(i.priority.ID), ""); ok {
			i.priority = p
		} else {
			i.priority = metadata.FirstPriority(i.priorities)
		}
		custom := map[string]json.RawMessage{}
		errs := i.apply(in, custom)
		wrong, err := i.checkPeople(r.Context(), tx, before, u.AccountID, grants, in.assigns())
		if err != nil {
			return err
		}
		maps.Copy(errs, wrong)
		if err := invalid(errs); err != nil {
			return err
		}
		if err := i.settleComponents(r.Context(), tx, u); err != nil {
			return err
		}
		if err := i.settleVersions(r.Context(), tx, u); err != nil {
			return err
		}
		family, err := i.settleParent(r.Context(), tx, u, before, parent)
		if err != nil {
			return err
		}
		if !in.assignment && (in.transition == "" || in.screen != "") {
			if err := i.checkScreen(r.Context(), tx, u, in, custom, before); err != nil {
				return err
			}
		}
		if err := i.checkSecurity(r.Context(), tx, u.AccountID, grants, before, in); err != nil {
			return err
		}
		if err := CheckPictures(r.Context(), tx, u, i.id, "description", i.description, before.description); err != nil {
			return err
		}
		changed, err := i.readCustom(r.Context(), tx, u, custom, customKeys(actions))
		if err != nil {
			return err
		}
		if err := i.act(r.Context(), tx, u, actions, &changed); err != nil {
			return err
		}
		// Reassignment can end our access. Save custom values and the comment while we still have it.
		extra, err := i.saveCustom(r.Context(), tx, u, changed)
		if err != nil {
			return err
		}
		links, err := i.saveLinks(r.Context(), tx, u, linked)
		if err != nil {
			return err
		}
		extra = append(extra, links...)
		parts, err := i.saveComponents(r.Context(), tx, before.components)
		if err != nil {
			return err
		}
		extra = append(extra, parts...)
		shipped, err := i.saveVersions(r.Context(), tx, before)
		if err != nil {
			return err
		}
		extra = append(extra, shipped...)
		var commentID int64
		if in.comment != nil {
			if err := CheckPictures(r.Context(), tx, u, i.id, "comment", in.comment.Body, nil); err != nil {
				return err
			}
			if commentID, err = AddComment(r.Context(), tx, u, i.id, in.comment.Body, limits); err != nil {
				return err
			}
		}
		if i.kind.ID != before.kind.ID {
			var ref struct{ StatusID string }
			if raw := in.Fields["issuetype"]; raw != nil && json.Unmarshal(raw, &ref) != nil {
				return httpapi.Invalid(map[string]string{"issuetype": badType})
			}
			choice := ref.StatusID
			if err := i.changeWorkflow(r.Context(), tx, u, choice); err != nil {
				return err
			}
		}
		if in.transition != "" || i.status.ID != before.status.ID {
			if err := i.settleResolution(r.Context(), tx); err != nil {
				return err
			}
			if err := i.saveResolution(r.Context(), tx); err != nil {
				return err
			}
		}
		err = tx.QueryRow(r.Context(), `UPDATE issues SET level_id=nullif($13::text,'')::bigint,type_id = $2, priority_id = $3, summary = $4, description = $5,
				assignee_account_id = $6, reporter_account_id = $7, labels = $8, due_date = $9, status_id = $10, in_backlog = $11, parent_id = $14, original_estimate = $15, remaining_estimate = $16, updated_at = clock_timestamp()
			WHERE id = $1 AND `+access.VisibleIssue("issues", "$12")+` RETURNING updated_at`,
			i.id, i.kind.ID, i.priority.ID, i.summary, i.description, i.assignee, i.reporter, i.labels, i.due, i.status.ID, i.inBacklog, u.AccountID, i.level, i.parent, i.original, i.remaining).Scan(&i.updated)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if len(family) > 0 {
			if err := i.joinFamily(r.Context(), tx, u); err != nil {
				return err
			}
			extra = append(extra, family...)
		}
		mentioned := i.mentioned(before, changed)
		if err := i.autoWatch(r.Context(), tx, u, before, mentioned); err != nil {
			return err
		}
		var inComment []string
		if in.comment != nil {
			inComment = Mentioned(in.comment.Body, nil)
			if err := AutoWatch(r.Context(), tx, u, i.id, commentID, append(inComment, u.AccountID)...); err != nil {
				return err
			}
		}
		changes, err := i.changesFrom(r.Context(), tx, before)
		if err != nil {
			return err
		}
		changes = append(changes, extra...)
		id, err := Record(r.Context(), tx, i.id, u, changes...)
		if err != nil {
			return err
		}
		finished, was := i.status.Category == metadata.Finished, before.status.Category == metadata.Finished
		event := notifications.Event{ChangeID: id, Status: i.status.ID != before.status.ID, Resolved: finished && !was, Reopened: was && !finished,
			Updated: slices.ContainsFunc(changes, Change.edits), Mentioned: mentioned, CommentID: commentID, InComment: inComment}
		if deref(i.assignee) != deref(before.assignee) {
			event.Assignee, event.Unassigned = deref(i.assignee), i.assignee == nil
		}
		return notifications.Send(r.Context(), tx, u.AccountID, i.id, event)
	})
}

// mentioned returns the people and groups, by ID, that the description and the
// long text fields mention after a change and didn't before, each once. Every
// save of an issue asks it once, so a person hears of one change once.
func (i issue) mentioned(before issue, custom customChange) []string {
	accounts := append(Mentioned(i.description, before.description), custom.mentioned()...)
	slices.Sort(accounts)
	return slices.Compact(accounts)
}

func writable(r *http.Request, tx pgx.Tx, u auth.User, need access.Permission, groups ...string) (issue, access.Grants, error) {
	i, err := find(r, tx, u)
	if err != nil {
		return issue{}, access.Grants{}, err
	}
	grants, err := access.RequireOnIssue(r.Context(), tx, u.AccountID, i.projectID, i.id, need, groups...)
	if err != nil {
		return issue{}, access.Grants{}, err
	}
	if err := lockWorkflow(r.Context(), tx, u, i.projectID); err != nil {
		return issue{}, access.Grants{}, err
	}
	// Read the issue again after RequireOnIssue has locked it.
	i, err = findNamed(r.Context(), tx, u, strconv.FormatInt(i.id, 10))
	return i, grants, err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		return s.removeOne(r, tx, u)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) removeOne(r *http.Request, tx pgx.Tx, u auth.User) error {
	i, _, err := writable(r, tx, u, access.DeleteIssues)
	if err != nil {
		return err
	}
	if err := s.deleteSubtasks(r, tx, u, i); err != nil {
		return err
	}
	return s.delete(r, tx, u, i.id)
}

func (s *Service) editMeta(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	all, err := s.formFields(r, u, i.projectID)
	if err != nil {
		return err
	}
	form, err := s.onForm(r.Context(), u, all, i.projectID, i.kind.ID, i.id, s.Auth.Origin(r))
	if err != nil {
		return err
	}
	data, err := orderedFields(form, true)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, map[string]json.RawMessage{"fields": data})
	return nil
}

// window returns the part of all that the page parameters ask for.
func window[T any](q url.Values, all []T) (part []T, startAt int64, maxResults int32, total int64, err error) {
	startAt, maxResults, err = httpapi.Page(q, 50, 200)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	return httpapi.Slice(all, startAt, maxResults), startAt, maxResults, int64(len(all)), nil
}

func (s *Service) createMetaTypes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.Projects.Find(r.Context(), u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	var all []api.IssueTypeIssueCreateMetadata
	for _, t := range metadata.TypesAPI(p.Types, s.Auth.Origin(r)) {
		all = append(all, api.IssueTypeIssueCreateMetadata{AvatarId: t.AvatarId, Self: t.Self, Id: t.Id, Name: t.Name, Description: t.Description, Subtask: t.Subtask, HierarchyLevel: t.HierarchyLevel})
	}
	part, startAt, maxResults, total, err := window(r.URL.Query(), all)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.PageOfCreateMetaIssueTypes{IssueTypes: &part, StartAt: &startAt, MaxResults: &maxResults, Total: &total,
		AdditionalProperties: map[string]any{"defaultIssueTypeId": strconv.Itoa(metadata.FirstType(p.Types).ID)}})
	return nil
}

func (s *Service) createMetaFields(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.Projects.Find(r.Context(), u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	kind, ok := metadata.FindType(p.Types, r.PathValue("issueTypeId"), "")
	if !ok {
		return httpapi.Fail(http.StatusNotFound, "The issue type was not found.")
	}
	form, err := s.formFields(r, u, p.ID)
	if err != nil {
		return err
	}
	all, err := s.onForm(r.Context(), u, form, p.ID, kind.ID, 0, s.Auth.Origin(r))
	if err != nil {
		return err
	}
	part, startAt, maxResults, total, err := window(r.URL.Query(), all)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.PageOfCreateMetaIssueTypeWithField{Fields: &part, StartAt: &startAt, MaxResults: &maxResults, Total: &total})
	return nil
}

// createMetaAll is a version 2 operation: projects, types and fields in one
// answer, for older clients.
func (s *Service) createMetaAll(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	var keys []string
	if q.Get("projectKeys") != "" {
		keys = strings.Split(q.Get("projectKeys"), ",")
	}
	found, err := s.Projects.Visible(r.Context(), u, keys)
	if err != nil {
		return err
	}
	type issueType struct {
		api.IssueTypeDetails
		Fields json.RawMessage `json:"fields,omitempty"`
	}
	origin := s.Auth.Origin(r)
	var all formFields
	withFields := strings.Contains(q.Get("expand"), "projects.issuetypes.fields")
	if withFields {
		ids := make([]int64, len(found))
		for n, p := range found {
			ids[n] = p.ID
		}
		all, err = s.formFields(r, u, ids...)
		if err != nil {
			return err
		}
	}
	out := make([]map[string]any, len(found))
	for n, p := range found {
		var types []issueType
		for _, t := range p.Types {
			entry := issueType{IssueTypeDetails: t.API(origin)}
			if withFields {
				form, err := s.onForm(r.Context(), u, all, p.ID, t.ID, 0, s.Auth.Origin(r))
				if err != nil {
					return err
				}
				entry.Fields, err = orderedFields(form, false)
				if err != nil {
					return err
				}
			}
			types = append(types, entry)
		}
		link := projects.Link(origin, p.ID, p.Key, p.Name)
		out[n] = map[string]any{"self": link.Self, "id": link.Id, "key": p.Key, "name": p.Name, "issuetypes": types}
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"projects": out})
	return nil
}
