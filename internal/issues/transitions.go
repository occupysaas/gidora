package issues

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/rules"
)

// MoveRoutes registers the operations for moving issues.
func (s *Service) MoveRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issue/{issueIdOrKey}/transitions"
	mux.HandleFunc("GET "+path, s.Auth.Require(s.transitions))
	mux.HandleFunc("POST "+path, s.Auth.Require(s.transition))
	mux.HandleFunc("GET /rest/gidora/1/issue/{issueIdOrKey}/unavailable-moves", s.Auth.Require(s.unavailable))
	mux.HandleFunc("PUT /rest/agile/1.0/issue/rank", s.Auth.Require(s.rank))
}

func (s *Service) transitions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "Invalid transition query.")
	}
	for key, values := range q {
		valid := len(values) == 1
		switch key {
		case "transitionId":
		case "expand":
			valid = valid && values[0] == "transitions.fields"
		case "skipRemoteOnlyCondition", "sortByOpsBarAndStatus", "includeUnavailableTransitions":
			valid = valid && (values[0] == "true" || values[0] == "false")
		default:
			valid = false
		}
		if !valid {
			return httpapi.Fail(http.StatusBadRequest, "Unsupported transition query.")
		}
	}
	all, err := available(r.Context(), s.DB, u, i, false)
	if err != nil {
		return err
	}
	out := []api.IssueTransition{}
	var meta []api.FieldCreateMetadata
	expanded := map[string]json.RawMessage{"": json.RawMessage("{}")}
	yes, no := true, false
	for _, entry := range all {
		status := entry.target.API(s.Auth.Origin(r))
		if q.Has("transitionId") && q.Get("transitionId") != entry.id {
			continue
		}
		hasScreen := entry.screen != ""
		t := api.IssueTransition{Id: &entry.id, Name: &entry.name, To: &status, IsAvailable: &yes, IsGlobal: &entry.global, HasScreen: &hasScreen, IsInitial: &no, IsConditional: &entry.conditional}
		if q.Has("expand") {
			// Only moves that finish the issue have a resolution.
			key := entry.screen
			if key != "" && entry.target.Category == metadata.Finished {
				key += " finished"
			}
			if expanded[key] == nil {
				if meta == nil {
					form, err := s.formFields(r, u, i.projectID)
					if err != nil {
						return err
					}
					if meta, err = form.of(i.projectID, i.kind.ID); err != nil {
						return err
					}
					resolutions, err := metadata.ReadResolutions(r.Context(), s.DB)
					if err != nil {
						return err
					}
					meta = append(meta, moveFields(s.Auth.Origin(r), resolutions)...)
				}
				screen, err := fields.Form(r.Context(), s.DB, u.AccountID, i.projectID, i.kind.ID, entry.screen, "edit")
				if err != nil {
					return err
				}
				form := formMetadata(meta, screen, false, &entry)
				expanded[key], err = orderedFields(form, true)
				if err != nil {
					return err
				}
			}
			// Preserve screen order when encoding the fields object.
			t.AdditionalProperties = map[string]any{"fields": expanded[key]}
		}
		out = append(out, t)
	}
	httpapi.JSON(w, http.StatusOK, api.Transitions{Transitions: &out})
	return nil
}

func (s *Service) transition(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return err
	}
	invalid := httpapi.Invalid(map[string]string{"transition": "Send a transition ID and optional field changes."})
	q, err := url.ParseQuery(r.URL.RawQuery)
	prefer := q.Get("preferFieldAssociatedErrors")
	if err != nil || len(q) > 0 && (len(q) != 1 || len(q["preferFieldAssociatedErrors"]) != 1 || prefer != "true" && prefer != "false") {
		return invalid
	}
	var target struct {
		ID string `json:"id"` // clients also send its name and more
	}
	if json.Unmarshal(body["transition"], &target) != nil || target.ID == "" {
		return invalid
	}
	in := input{transition: target.ID}
	for name, value := range body {
		switch name {
		case "transition":
		case "fields":
			if json.Unmarshal(value, &in.Fields) != nil {
				return invalid
			}
		case "update":
			var updates map[string]json.RawMessage
			if json.Unmarshal(value, &updates) != nil {
				return invalid
			}
			in.Update = make(map[string][]map[string]json.RawMessage)
			for key, ops := range updates {
				var list []map[string]json.RawMessage
				if json.Unmarshal(ops, &list) != nil || len(list) == 0 {
					return httpapi.Invalid(map[string]string{key: "Supply field operations."})
				}
				for _, op := range list {
					if len(op) != 1 {
						return httpapi.Invalid(map[string]string{key: "Supply one operation at a time."})
					}
				}
				in.Update[key] = list
			}
		default:
			return invalid
		}
	}
	if operations, sent := in.Update["comment"]; sent {
		comment, message := commentToAdd(operations)
		if message != "" {
			return httpapi.Invalid(map[string]string{"comment": message})
		}
		in.comment = &comment
		delete(in.Update, "comment")
	}
	if err := s.change(r, u, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type move struct {
	id, name, screen    string
	canAssign           bool
	canComment          bool
	global, conditional bool
	target              metadata.Status
	needs               []rules.Need // what u lacks to make it
	allowed             bool
	actions             []rules.Action
}

func lockWorkflow(ctx context.Context, tx pgx.Tx, u auth.User, project int64) error {
	_, err := tx.Exec(ctx, `SELECT FROM workflows w JOIN projects p ON w.id IN (SELECT workflow_id FROM scheme_workflows WHERE scheme_id=p.workflow_scheme_id)
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) FOR SHARE OF w`, project, u.AccountID)
	return err
}

// available returns the moves that u may make now. Everything that lets a person
// change a status must ask it, under the locks of writable.
func available(ctx context.Context, db metadata.Querier, u auth.User, i issue, initial bool) ([]move, error) {
	all, err := moves(ctx, db, u, i, initial)
	return slices.DeleteFunc(all, func(m move) bool { return !m.allowed }), err
}

// moves returns the moves from the current status, and whether u meets their
// conditions. It returns none if u can't change the status at all.
func moves(ctx context.Context, db metadata.Querier, u auth.User, i issue, initial bool) ([]move, error) {
	// Read the current status, the moves and the person in one snapshot, even on GET.
	rows, err := db.Query(ctx, `WITH here AS MATERIALIZED (
        SELECT issue_workflow(p,coalesce(i.type_id,$5::integer)) AS workflow_id, i.status_id, u.active, u.administrator,
            coalesce(i.assignee_account_id = u.account_id, false) AS assignee, coalesce(i.reporter_account_id = u.account_id, false) AS reporter,
            ARRAY(SELECT r.role_id::text FROM project_roles r WHERE r.project_id = p.id AND r.account_id = u.account_id) AS roles,
            ARRAY(SELECT g.group_id::text FROM group_people g WHERE g.account_id = u.account_id) AS groups,
            ARRAY(SELECT g.permission FROM project_permissions g WHERE g.project_id = p.id AND g.account_id = u.account_id
                UNION SELECT g.permission FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = u.account_id) AS granted
        FROM projects p JOIN users u ON u.account_id = $2
        LEFT JOIN issues i ON i.project_id = p.id AND i.id = $3 AND `+access.VisibleIssue("i", "$2")+`
        WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)))
    SELECT t->>'id', t->>'name', t->>'type' = 'GLOBAL', NULLIF(t->'conditions', 'null'), NULLIF(t->'actions', 'null'),
        coalesce(t #>> '{transitionScreen,parameters,screenId}', ''),
        h.active, h.administrator, h.assignee, h.reporter, h.roles, h.groups, h.granted,
        s.id, s.name, s.description, s.category::text
    FROM here h JOIN workflows w ON w.id = h.workflow_id
    CROSS JOIN LATERAL jsonb_array_elements(w.transitions) WITH ORDINALITY AS moves(t,n)
    JOIN statuses s ON s.id = (t->>'toStatusReference')::integer
    WHERE CASE WHEN $4 THEN t->>'type' = 'INITIAL'
        ELSE s.id <> h.status_id AND (t->>'type' = 'GLOBAL'
          OR t->'links' @> jsonb_build_array(jsonb_build_object('fromStatusReference', h.status_id::text)))
        END
    ORDER BY n`, i.projectID, u.AccountID, i.id, initial, i.kind.ID)
	if err != nil {
		return nil, err
	}
	var all []move
	for rows.Next() {
		var m move
		var conditions, actions []byte
		p := rules.Person{AccountID: u.AccountID}
		if err := rows.Scan(&m.id, &m.name, &m.global, &conditions, &actions, &m.screen,
			&p.Active, &p.Administrator, &p.Assignee, &p.Reporter, &p.Roles, &p.Groups, &p.Granted,
			&m.target.ID, &m.target.Name, &m.target.Description, &m.target.Category); err != nil {
			rows.Close()
			return nil, err
		}
		if !initial && !access.TransitionIssues.Allows(p.Administrator, p.Granted) {
			continue
		}
		var group *rules.Group
		if m.conditional = conditions != nil; m.conditional {
			group = &rules.Group{}
			if err := json.Unmarshal(conditions, group); err != nil {
				rows.Close()
				return nil, err
			}
		}
		if actions != nil {
			if err := json.Unmarshal(actions, &m.actions); err != nil {
				rows.Close()
				return nil, err
			}
		}
		m.canAssign = access.AssignIssues.Allows(p.Administrator, p.Granted)
		m.canComment = access.AddComments.Allows(p.Administrator, p.Granted)
		m.needs, m.allowed = group.Check(p)
		all = append(all, m)
	}
	return all, rows.Err()
}

// unavailable lists the moves from the current status that the person can't
// make, and why. It says nothing to someone who can't change the status at all.
func (s *Service) unavailable(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	all, err := moves(r.Context(), s.DB, u, i, false)
	if err != nil {
		return err
	}
	// Everyone who is signed in can list the names of all roles and groups.
	rows, err := s.DB.Query(r.Context(), "SELECT 'projectRole/' || id, name FROM roles UNION ALL SELECT 'group/' || id, name FROM groups")
	if err != nil {
		return err
	}
	names := map[string]string{}
	var id, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[id] = name; return nil }); err != nil {
		return err
	}
	out := api.UnavailableMoves{Moves: []api.UnavailableMove{}}
	for _, m := range all {
		if m.allowed {
			continue
		}
		move := api.UnavailableMove{Id: m.id, Name: m.name, To: m.target.API(s.Auth.Origin(r)), Needs: []api.MoveNeed{}}
		for _, need := range m.needs {
			choices := []api.MoveChoice{}
			for _, c := range need {
				choice := api.MoveChoice{Type: api.MoveChoiceType(c.Type)}
				switch c.Type {
				case "projectRole", "group":
					name, found := names[c.Type+"/"+c.ID]
					if !found {
						choice.Type = "other"
						break
					}
					choice.Id, choice.Name = &c.ID, &name
				case "permission":
					choice.Id = &c.ID
				}
				choices = append(choices, choice)
			}
			move.Needs = append(move.Needs, api.MoveNeed{AnyOf: choices})
		}
		out.Moves = append(out.Moves, move)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// A type edit can cross workflows without taking a transition.
func (i *issue) changeWorkflow(ctx context.Context, tx pgx.Tx, u auth.User, choice string) error {
	byType, err := metadata.TypeStatuses(ctx, tx, u.AccountID, i.projectID, []int{i.kind.ID})
	if err != nil {
		return err
	}
	all := byType[i.kind.ID]
	if slices.ContainsFunc(all, func(s metadata.Status) bool { return s.ID == i.status.ID }) {
		return nil
	}
	var next metadata.Status
	for _, s := range all {
		if choice != "" && strconv.Itoa(s.ID) == choice || choice == "" && s.Category == i.status.Category {
			next = s
			break
		}
	}
	if next.ID == 0 {
		if choice != "" {
			return httpapi.Invalid(map[string]string{"status": "Choose a status of the new workflow."})
		}
		if next, err = i.initialStatus(ctx, tx, u); err != nil {
			return err
		}
	}
	i.status = next
	if next.Category != metadata.ToDo && !i.follows() {
		i.inBacklog = false
	}
	return nil
}

// initialStatus is the one that a new issue of this type starts with.
func (i issue) initialStatus(ctx context.Context, tx pgx.Tx, u auth.User) (metadata.Status, error) {
	initial, err := moves(ctx, tx, u, issue{projectID: i.projectID, kind: i.kind}, true)
	if err != nil {
		return metadata.Status{}, err
	}
	if len(initial) == 0 {
		return metadata.Status{}, httpapi.Fail(409, "Missing initial transition.")
	}
	return initial[0].target, nil
}
