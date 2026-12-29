// Package access lists and checks the built-in permissions.
package access

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// LeadRole is the role of the lead. Every scheme grants it everything.
const LeadRole int64 = 1

type Permission string

const (
	BrowseProjects       Permission = "BROWSE_PROJECTS"
	CreateIssues         Permission = "CREATE_ISSUES"
	SetIssueSecurity     Permission = "SET_ISSUE_SECURITY"
	EditIssues           Permission = "EDIT_ISSUES"
	LinkIssues           Permission = "LINK_ISSUES"
	TransitionIssues     Permission = "TRANSITION_ISSUES"
	ScheduleIssues       Permission = "SCHEDULE_ISSUES"
	ManageSprints        Permission = "MANAGE_SPRINTS_PERMISSION"
	AssignIssues         Permission = "ASSIGN_ISSUES"
	AssignableUser       Permission = "ASSIGNABLE_USER"
	ModifyReporter       Permission = "MODIFY_REPORTER"
	DeleteIssues         Permission = "DELETE_ISSUES"
	MoveIssues           Permission = "MOVE_ISSUES"
	WorkOnIssues         Permission = "WORK_ON_ISSUES"
	EditOwnWorklogs      Permission = "EDIT_OWN_WORKLOGS"
	EditAllWorklogs      Permission = "EDIT_ALL_WORKLOGS"
	DeleteOwnWorklogs    Permission = "DELETE_OWN_WORKLOGS"
	DeleteAllWorklogs    Permission = "DELETE_ALL_WORKLOGS"
	AddComments          Permission = "ADD_COMMENTS"
	EditOwnComments      Permission = "EDIT_OWN_COMMENTS"
	DeleteAllComments    Permission = "DELETE_ALL_COMMENTS"
	DeleteOwnComments    Permission = "DELETE_OWN_COMMENTS"
	CreateAttachments    Permission = "CREATE_ATTACHMENTS"
	DeleteAllAttachments Permission = "DELETE_ALL_ATTACHMENTS"
	DeleteOwnAttachments Permission = "DELETE_OWN_ATTACHMENTS"
	ManageWatchers       Permission = "MANAGE_WATCHERS"
	AdministerProjects   Permission = "ADMINISTER_PROJECTS"
	Administer           Permission = "ADMINISTER"
	CreateProject        Permission = "CREATE_PROJECT"
	UserPicker           Permission = "USER_PICKER"
)

type rule struct {
	name        string
	serverAdmin bool
	global      bool
	everyone    bool
	onIssue     bool // about an issue that exists and that they can see already
}

var rules = map[Permission]rule{
	BrowseProjects:       {name: "Browse projects", serverAdmin: true},
	CreateIssues:         {name: "Create issues", serverAdmin: true},
	SetIssueSecurity:     {name: "Set issue security", serverAdmin: true, onIssue: true},
	EditIssues:           {name: "Edit issues", serverAdmin: true, onIssue: true},
	LinkIssues:           {name: "Link issues", serverAdmin: true, onIssue: true},
	TransitionIssues:     {name: "Change issue status", serverAdmin: true, onIssue: true},
	ScheduleIssues:       {name: "Order issues and move them to or from the backlog", serverAdmin: true},
	ManageSprints:        {name: "Manage sprints", serverAdmin: true},
	AssignIssues:         {name: "Assign issues", serverAdmin: true, onIssue: true},
	AssignableUser:       {name: "Be assigned issues"},
	ModifyReporter:       {name: "Change the reporter", serverAdmin: true},
	DeleteIssues:         {name: "Delete issues", serverAdmin: true, onIssue: true},
	MoveIssues:           {name: "Move issues to another project", serverAdmin: true, onIssue: true},
	WorkOnIssues:         {name: "Work on issues", serverAdmin: true, onIssue: true},
	EditOwnWorklogs:      {name: "Edit own worklogs", serverAdmin: true, onIssue: true},
	EditAllWorklogs:      {name: "Edit all worklogs", serverAdmin: true, onIssue: true},
	DeleteOwnWorklogs:    {name: "Delete own worklogs", serverAdmin: true, onIssue: true},
	DeleteAllWorklogs:    {name: "Delete all worklogs", serverAdmin: true, onIssue: true},
	AddComments:          {name: "Add comments", serverAdmin: true, onIssue: true},
	EditOwnComments:      {name: "Edit own comments", serverAdmin: true, onIssue: true},
	DeleteAllComments:    {name: "Delete any comment", serverAdmin: true, onIssue: true},
	DeleteOwnComments:    {name: "Delete own comments", serverAdmin: true, onIssue: true},
	CreateAttachments:    {name: "Add files", serverAdmin: true, onIssue: true},
	DeleteAllAttachments: {name: "Delete any file", serverAdmin: true, onIssue: true},
	DeleteOwnAttachments: {name: "Delete own files", serverAdmin: true, onIssue: true},
	ManageWatchers:       {name: "Manage other people’s watches", serverAdmin: true, onIssue: true},
	AdministerProjects:   {name: "Manage projects", serverAdmin: true},
	Administer:           {name: "Manage the server", serverAdmin: true, global: true},
	CreateProject:        {name: "Create projects", serverAdmin: true, global: true},
	UserPicker:           {name: "Search visible people", global: true, everyone: true},
}

func All() []Permission {
	keys := make([]Permission, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	return keys
}

func (p Permission) Name() string     { return rules[p].name }
func (p Permission) Global() bool     { return rules[p].global }
func (p Permission) Assignable() bool { return p.Name() != "" && !p.Global() && p != ModifyReporter }

// OnIssue says whether a holder on an existing issue can have p.
func (p Permission) OnIssue() bool { return rules[p].onIssue }

func (p Permission) Allows(serverAdmin bool, keys []string) bool {
	r := rules[p]
	return r.everyone || serverAdmin && r.serverAdmin || p.Assignable() && slices.Contains(keys, string(p))
}

var Forbidden = httpapi.Fail(http.StatusForbidden, "You don’t have permission to make this change.")

type Grants struct {
	Lead  string
	admin bool
	keys  []string
}

func (g Grants) Can(p Permission) bool { return p.Allows(g.admin, g.keys) }

// Require locks the project and returns the current grants and lead. It locks the
// project, its permission and security schemes, the groups and then the roles of the viewer, and
// reads the permissions in a fresh snapshot after that, so that a change that
// takes one away either finished before or waits.
func Require(ctx context.Context, tx pgx.Tx, viewer string, project int64, need Permission) (Grants, error) {
	return RequireOnIssue(ctx, tx, viewer, project, 0, need)
}

// RequireOnIssue also checks grants that depend on the issue before the change.
// It also locks the named groups before the roles.
func RequireOnIssue(ctx context.Context, tx pgx.Tx, viewer string, project, issue int64, need Permission, groups ...string) (Grants, error) {
	grants, err := require(ctx, tx, viewer, project, issue, need, groups...)
	if err != nil {
		return Grants{}, err
	}
	return grants, refuseArchived(ctx, tx, viewer, project, issue)
}

func require(ctx context.Context, tx pgx.Tx, viewer string, project, issue int64, need Permission, groups ...string) (Grants, error) {
	var g Grants
	missing := httpapi.Fail(http.StatusNotFound, "The project was not found.")
	if issue != 0 {
		missing = httpapi.Fail(http.StatusNotFound, "The issue was not found.")
	}
	err := tx.QueryRow(ctx, `SELECT p.lead_account_id, u.administrator FROM projects p JOIN users u ON u.account_id = $2
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) AND u.active
		FOR UPDATE OF p FOR SHARE OF u`, project, viewer).Scan(&g.Lead, &g.admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grants{}, missing
	}
	if err != nil {
		return Grants{}, err
	}
	// Before the groups, because it says which of them matter.
	if _, err := tx.Exec(ctx, `SELECT FROM permission_schemes s JOIN projects p ON p.permission_scheme_id = s.id
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) FOR SHARE OF s`, project, viewer); err != nil {
		return Grants{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT FROM security_schemes s JOIN projects p ON p.security_scheme_id=s.id
		WHERE p.id=$1 AND p.id IN (SELECT visible_projects($2)) FOR SHARE OF s`, project, viewer); err != nil {
		return Grants{}, err
	}
	if err := LockRoles(ctx, tx, viewer, project, viewer, groups...); err != nil {
		return Grants{}, err
	}
	if issue != 0 {
		// Trash, restore and deletion of fields all update the screen revision.
		if _, err := tx.Exec(ctx, "SELECT FROM screen_revision FOR SHARE"); err != nil {
			return Grants{}, err
		}
		tag, err := tx.Exec(ctx, `SELECT FROM issues i WHERE i.id = $1 AND i.project_id = $2 AND `+VisibleIssue("i", "$3")+" FOR UPDATE", issue, project, viewer)
		if err != nil {
			return Grants{}, err
		}
		if tag.RowsAffected() == 0 {
			return Grants{}, missing
		}
	}
	err = tx.QueryRow(ctx, `SELECT ARRAY(
			SELECT permission FROM project_permissions g WHERE g.project_id = p.id AND g.account_id = $1
			UNION
			SELECT permission FROM issue_permissions g WHERE g.issue_id = $3 AND g.project_id = p.id AND g.account_id = $1)
		FROM visible_projects($1) AS p(id) WHERE p.id = $2 AND ($3::bigint=0 OR EXISTS (SELECT 1 FROM issues i WHERE i.id=$3 AND i.project_id=p.id AND `+VisibleIssue("i", "$1")+`))`, viewer, project, issue).Scan(&g.keys)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grants{}, missing
	}
	if err != nil {
		return Grants{}, err
	}
	if g.Can(need) {
		return g, nil
	}
	return Grants{}, Forbidden
}

// NamedInMoves is SQL for the IDs that conditions of the moves of a workflow w
// name in a parameter, however deep. It takes only SQL from the caller.
func NamedInMoves(parameter string) string {
	return `(SELECT unnest(string_to_array(list #>> '{}', ',')) FROM jsonb_path_query(w.transitions, '$[*].conditions.**.` + parameter + `') AS list)`
}

// WorkflowsNaming returns the names of the workflows with a move that names this ID.
// Lock what it stands for first. Someone who saves a workflow does that too, so
// this sees every use.
func WorkflowsNaming(ctx context.Context, tx pgx.Tx, parameter, id string) ([]string, error) {
	rows, err := tx.Query(ctx, "SELECT w.name FROM workflows w WHERE $1 IN "+NamedInMoves(parameter)+" ORDER BY 1", id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// LockRoles locks the groups and roles that can give the account a permission in
// the project or let it make a move, plus any groups named by the caller.
// Require locks the project and its schemes first. Read permissions in
// a fresh snapshot afterwards, in case one changed while we waited.
func LockRoles(ctx context.Context, tx pgx.Tx, viewer string, project int64, account string, also ...string) error {
	// Someone who leaves a group must not finish a change with its permissions.
	if _, err := tx.Exec(ctx, `SELECT g.id FROM groups g
		WHERE (g.id IN (SELECT group_id FROM group_people WHERE account_id = $2)
			AND (g.id IN (SELECT group_id FROM project_groups WHERE project_id = $1)
				OR g.id IN (SELECT s.group_id FROM permission_grants s JOIN projects p ON p.permission_scheme_id = s.scheme_id WHERE p.id = $1)
					OR g.id IN (SELECT m.group_id FROM security_members m JOIN security_levels l ON l.id=m.level_id
					JOIN projects p ON p.security_scheme_id=l.scheme_id WHERE p.id=$1)
				OR EXISTS (SELECT 1 FROM projects p JOIN workflows w ON w.id IN (SELECT workflow_id FROM scheme_workflows WHERE scheme_id=p.workflow_scheme_id)
					WHERE p.id = $1 AND g.id::text IN `+NamedInMoves("groupIds")+`))
				OR g.id::text = ANY($4) OR lower(g.name) IN (SELECT lower(name) FROM unnest($4::text[]) name))
			AND $1 IN (SELECT visible_projects($3))
		ORDER BY g.id FOR SHARE OF g`, project, account, viewer, also); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT r.id FROM roles r JOIN project_roles m ON m.role_id = r.id
		WHERE m.project_id = $1 AND m.account_id = $2 AND m.project_id IN (SELECT visible_projects($3))
		ORDER BY r.id FOR SHARE OF r`, project, account, viewer)
	return err
}
