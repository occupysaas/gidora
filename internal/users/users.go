// Package users finds people, and says who is in which group.
package users

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/projects"
)

// Service answers the operations for people and groups.
type Service struct {
	DB       *pgxpool.Pool
	Auth     *auth.Service
	Projects *projects.Service
	Issues   *issues.Service
}

// Routes adds the operations.
func (s *Service) Routes(mux *http.ServeMux) {
	s.peopleRoutes(mux)
	mux.HandleFunc("GET /rest/api/3/user", s.Auth.Require(s.get))
	mux.HandleFunc("GET /rest/api/3/user/search", s.Auth.Require(s.find))
	mux.HandleFunc("GET /rest/api/3/user/assignable/search", s.Auth.Require(s.findAssignable))
	mux.HandleFunc("GET /rest/api/3/user/viewissue/search", s.Auth.Require(s.findViewers))
	mux.HandleFunc("GET /rest/api/3/user/bulk", s.Auth.Require(s.bulk))
	mux.HandleFunc("GET /rest/api/3/users/search", s.Auth.Require(s.all))
	mux.HandleFunc("GET /rest/api/3/group/bulk", s.Auth.Require(s.groups))
	mux.HandleFunc("GET /rest/api/3/group/member", s.Auth.Require(s.members))
	mux.HandleFunc("GET /rest/api/3/groups/picker", s.Auth.Require(s.findGroups))
	mux.HandleFunc("GET /rest/api/3/user/groups", s.Auth.Require(s.userGroups))
	mux.HandleFunc("POST /rest/api/3/group", s.Auth.Require(s.createGroup))
	mux.HandleFunc("DELETE /rest/api/3/group", s.Auth.Require(s.deleteGroup))
	mux.HandleFunc("POST /rest/api/3/group/user", s.Auth.Require(s.addToGroup))
	mux.HandleFunc("DELETE /rest/api/3/group/user", s.Auth.Require(s.removeFromGroup))
	mux.HandleFunc("GET /rest/gidora/1/group", s.Auth.Require(s.allGroups))
	mux.HandleFunc("GET /rest/gidora/1/group/mention/search", s.Auth.Require(s.findGroupsToMention))
	mux.HandleFunc("PUT /rest/gidora/1/group/{groupId}", s.Auth.Require(s.renameGroup))
}

// from starts every query for people. $1 is the viewer.
const from = " FROM users u WHERE u.account_id IN (SELECT visible_users($1))"

// list returns the people that viewer can see. rest continues the WHERE clause,
// and its own arguments start at $2.
func (s *Service) list(ctx context.Context, viewer auth.User, rest string, args ...any) ([]auth.User, error) {
	rows, err := s.DB.Query(ctx, "SELECT "+auth.Columns+from+rest, append([]any{viewer.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, auth.ScanUser)
}

var missingPerson = httpapi.Fail(http.StatusNotFound, "The person was not found.")

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	if q.Get("accountId") == "" {
		return httpapi.Fail(http.StatusBadRequest, "accountId is missing.")
	}
	found, err := s.list(r.Context(), u, " AND u.account_id = $2", q.Get("accountId"))
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return missingPerson
	}
	person := found[0]
	out := person.API(s.Auth.Origin(r), u)
	if expands(q, "groups") && (access.Administer.Allows(u.Administrator, nil) || u.AccountID == person.AccountID) {
		items, err := s.groupsOf(r.Context(), person)
		if err != nil {
			return err
		}
		size := int32(len(items))
		out.Groups = &api.SimpleListWrapperGroupName{Size: &size, Items: &items}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// The answers are plain lists, which can't say that a page was cut short, so
// the limit is high.
const mostPeople = 1000

// reply answers with one page of the people that list returns.
func (s *Service) reply(w http.ResponseWriter, r *http.Request, u auth.User, rest string, args ...any) error {
	return s.peoplePage(w, r, u, false, rest, args...)
}

func (s *Service) peoplePage(w http.ResponseWriter, r *http.Request, u auth.User, firstThousand bool, rest string, args ...any) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, mostPeople)
	if err != nil {
		return err
	}
	if firstThousand {
		maxResults = min(maxResults, int32(mostPeople-min(startAt, mostPeople)))
	}
	// First, so that their numbers don't depend on rest.
	args = append([]any{maxResults, startAt}, args...)
	found, err := s.list(r.Context(), u, rest+" ORDER BY lower(u.display_name), u.account_id LIMIT $2 OFFSET $3", args...)
	if err != nil {
		return err
	}
	out := make([]api.User, len(found))
	for i, person := range found {
		out[i] = person.API(s.Auth.Origin(r), u)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// matching finds active people by the query and accountId parameters, which are
// $4 and $5. Only administrators, $6, find other people by email address: anyone
// else could use the search to find out addresses.
const matching = ` AND u.active AND ($5::text = '' OR u.account_id = $5)
	AND (strpos(lower(u.display_name), lower($4)) > 0 OR ($6 OR u.account_id = $1) AND strpos(u.email::text, lower($4)) > 0)`

func (s *Service) find(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	if !access.UserPicker.Allows(u.Administrator, nil) {
		return access.Forbidden
	}
	if q.Has("property") {
		return httpapi.Fail(http.StatusBadRequest, "property is not supported.")
	}
	if !q.Has("query") && q.Get("accountId") == "" {
		return httpapi.Fail(http.StatusBadRequest, "Send query or accountId.")
	}
	return s.reply(w, r, u, matching, q.Get("query"), q.Get("accountId"), u.Administrator)
}

// An assignee can gain access by taking the issue. Mentions need access now.
var afterAssignment = ` AND ($8::bigint=0 OR EXISTS (SELECT 1 FROM issues i
	CROSS JOIN LATERAL (SELECT i.project_id,i.level_id,i.reporter_account_id,u.account_id AS assignee_account_id) candidate
	WHERE i.id=$8 AND ` + access.VisibleIssue("i", "$1") + " AND " + access.VisibleIssue("candidate", "u.account_id") + "))"

var issueReader = " AND ($8::bigint=0 OR EXISTS (SELECT 1 FROM issues i WHERE i.id=$8 AND " + access.VisibleIssue("i", "$1") + " AND " + access.VisibleIssue("i", "u.account_id") + "))"

func (s *Service) findAssignable(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	issue := q.Get("issueKey")
	if issue == "" {
		issue = q.Get("issueId")
	}
	var projectID, issueID int64
	switch {
	case issue != "":
		id, err := s.Issues.Named(r.Context(), u, issue)
		if err != nil {
			return err
		}
		projectID, issueID = id.ProjectID, id.ID
	case q.Get("project") != "":
		project, err := s.Projects.Find(r.Context(), u, q.Get("project"))
		if err != nil {
			return err
		}
		projectID = project.ID
	default:
		return httpapi.Fail(http.StatusBadRequest, "Send project, issueKey or issueId.")
	}
	return s.reply(w, r, u, matching+" AND u.account_id IN (SELECT assignable_users($7, $1))"+afterAssignment,
		q.Get("query"), q.Get("accountId"), u.Administrator, projectID, issueID)
}

// mentionPlace returns the project of a text, and its issue if it has one, from
// the issueKey or projectKey parameter. Only people who can see that get it.
func (s *Service) mentionPlace(r *http.Request, u auth.User) (projectID, issueID int64, err error) {
	q := r.URL.Query()
	switch {
	case q.Get("issueKey") != "":
		id, err := s.Issues.Named(r.Context(), u, q.Get("issueKey"))
		return id.ProjectID, id.ID, err
	case q.Get("projectKey") != "":
		project, err := s.Projects.Find(r.Context(), u, q.Get("projectKey"))
		return project.ID, 0, err
	}
	return 0, 0, httpapi.Fail(http.StatusBadRequest, "Send issueKey or projectKey.")
}

// findViewers finds people who can see an issue, for mentions.
func (s *Service) findViewers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	projectID, issueID, err := s.mentionPlace(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	return s.reply(w, r, u, matching+" AND NOT u.program AND u.account_id IN (SELECT project_viewers($7))"+issueReader,
		q.Get("query"), q.Get("accountId"), u.Administrator, projectID, issueID)
}

// bulk returns the people with these account IDs, without those that u can't see.
func (s *Service) bulk(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	ids := q["accountId"]
	if len(ids) == 0 {
		return httpapi.Fail(http.StatusBadRequest, "accountId is missing.")
	}
	startAt, maxResults, err := httpapi.Page(q, 10, 200)
	if err != nil {
		return err
	}
	found, err := s.list(r.Context(), u, " AND u.account_id = ANY($2) ORDER BY u.account_id", ids)
	if err != nil {
		return err
	}
	total, origin := int64(len(found)), s.Auth.Origin(r)
	values := []api.User{}
	for _, person := range found[min(startAt, total):min(startAt+int64(maxResults), total)] {
		values = append(values, person.API(origin, u))
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanUser{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

func (s *Service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.reply(w, r, u, "")
}
