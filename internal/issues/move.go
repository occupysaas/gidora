package issues

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/components"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/versions"
)

// This file is the only place that gives an issue another project. An issue keeps
// its ID, so everything that belongs to it comes along. docs/designs/a29-move-issues.md
// says what becomes of the things that belong to the old project.

// destination is where a job puts a group of issues.
type destination struct {
	Project     int64                 `json:"project"`
	Type        int                   `json:"type"`
	Parent      int64                 `json:"parent,omitempty"`
	Statuses    map[string]string     `json:"statuses,omitempty"` // new ones by old ones
	InferStatus bool                  `json:"inferStatus,omitempty"`
	Fields      map[string]movedValue `json:"fields,omitempty"`
}

// movedValue is written as for an edit. With retain, only issues without a value get it.
type movedValue struct {
	Retain bool            `json:"retain"`
	Value  json.RawMessage `json:"value"`
}

// cannotMove names the reason that the list of failures shows. The web app has a text for each.
func cannotMove(reason string) error { return httpapi.Invalid(map[string]string{"move": reason}) }

func isTrue(b *bool) bool { return b != nil && *b }

func (s *Service) submitMove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.IssueBulkMovePayload](w, r)
	if err != nil {
		return err
	}
	custom, err := fields.List(r.Context(), s.DB, nil)
	if err != nil {
		return err
	}
	kinds := map[string]string{}
	for _, f := range custom {
		kinds[f.Key()] = f.Kind
	}
	var names, groups []string
	plan := map[string]destination{}
	for _, key := range slices.Sorted(maps.Keys(body.TargetToSourcesMapping)) {
		source := body.TargetToSourcesMapping[key]
		to, err := s.readDestination(r.Context(), u, key, source, kinds)
		if err != nil {
			return err
		}
		listed := valuesOf(source.IssueIdsOrKeys)
		if len(listed) == 0 {
			return badBulk
		}
		group := strconv.Itoa(len(plan))
		plan[group] = to
		for _, name := range listed {
			names, groups = append(names, name), append(groups, group)
		}
	}
	return s.queueBulk(w, r, u, "move", plan, body.SendBulkNotification, names, groups)
}

func (s *Service) readDestination(ctx context.Context, u auth.User, key string, source api.TargetToSourcesMapping, kinds map[string]string) (to destination, err error) {
	parts := strings.Split(key, ",")
	for n := range parts {
		parts[n] = strings.TrimSpace(parts[n])
	}
	if len(parts) < 2 || len(parts) > 3 {
		return to, badBulk
	}
	project, err := s.Projects.Find(ctx, u, parts[0])
	var known *httpapi.Error
	if errors.As(err, &known) {
		return to, httpapi.Invalid(map[string]string{"project": "Choose a project."})
	}
	if err != nil {
		return to, err
	}
	kind, ok := metadata.FindType(project.Types, parts[1], "")
	if !ok {
		return to, httpapi.Invalid(map[string]string{"issuetype": badType})
	}
	to = destination{Project: project.ID, Type: kind.ID, Statuses: map[string]string{}, Fields: map[string]movedValue{}, InferStatus: isTrue(source.InferStatusDefaults)}
	if len(parts) == 3 && parts[2] != "" {
		parent, err := findNamed(ctx, s.DB, u, parts[2])
		if errors.Is(err, errNotFound) {
			return to, httpapi.Invalid(map[string]string{"parent": errNotFound.Message})
		}
		if err != nil {
			return to, err
		}
		if message := (issue{projectID: project.ID, kind: kind}).wrongParent(parent); message != "" {
			return to, httpapi.Invalid(map[string]string{"parent": message})
		}
		to.Parent = parent.id
	}
	// Gidora has no classifications.
	if len(valuesOf(source.TargetClassification)) > 0 {
		return to, badBulk
	}
	for _, group := range valuesOf(source.TargetStatus) {
		if group == nil || group.Statuses == nil || to.InferStatus {
			return to, badBulk
		}
		for next, old := range *group.Statuses {
			for _, id := range old {
				if previous, twice := to.Statuses[id]; twice && previous != next {
					return to, badBulk
				}
				to.Statuses[id] = next
			}
		}
	}
	for _, group := range valuesOf(source.TargetMandatoryFields) {
		if group == nil || group.Fields == nil || isTrue(source.InferFieldDefaults) {
			return to, badBulk
		}
		for id, v := range *group.Fields {
			value, ok := movedField(id, kinds[id], v)
			if _, twice := to.Fields[id]; !ok || twice {
				return to, httpapi.Invalid(map[string]string{id: "Give this field a value of its kind."})
			}
			to.Fields[id] = movedValue{Retain: v.Retain == nil || *v.Retain, Value: value}
		}
	}
	return to, nil
}

// movedField turns a published value, a document or a list of strings, into the
// value that an edit of the field takes. Whether the project has it is checked later.
func movedField(id, kind string, v api.MovedFieldValue) (json.RawMessage, bool) {
	var value any
	if v.Type != nil && *v.Type == api.Adf {
		doc, ok := v.Value.(map[string]any)
		if !ok || id != "description" && kind != "textarea" {
			return nil, false
		}
		value = doc
	} else {
		list, ok := v.Value.([]any)
		if !ok {
			return nil, false
		}
		texts := make([]string, len(list))
		for n := range list {
			if texts[n], ok = list[n].(string); !ok {
				return nil, false
			}
		}
		named := func(property string) (any, bool) {
			all := []any{}
			for _, text := range texts {
				name := property
				if _, err := strconv.ParseInt(text, 10, 64); err != nil && kind != "" && property == "id" {
					name = "value" // a choice can go by its text
				}
				all = append(all, map[string]string{name: text})
			}
			return all, true
		}
		one := func(all any, ok bool) (any, bool) {
			switch list := all.([]any); len(list) {
			case 0:
				return nil, ok
			case 1:
				return list[0], ok
			}
			return nil, false
		}
		switch {
		case id == "labels":
			value = texts
		case id == "timetracking":
			if value, ok = one(list, true); value != nil {
				value = map[string]any{"originalEstimate": value}
			}
		case id == "components" || id == "versions" || id == "fixVersions" || kind == "multiselect":
			value, ok = named("id")
		case id == "security" && slices.Equal(texts, []string{"-1"}):
		case id == "priority" || id == "security" || kind == "select":
			value, ok = one(named("id"))
		case kind == "multiuserpicker":
			value, ok = named("accountId")
		case id == "assignee" || id == "reporter" || kind == "userpicker":
			value, ok = one(named("accountId"))
		case id == "summary" || id == "duedate" || slices.Contains([]string{"textfield", "float", "datepicker", "datetime"}, kind):
			if value, ok = one(list, true); ok && kind == "float" && value != nil {
				value = json.Number(texts[0])
			}
		default:
			ok = false
		}
		if !ok {
			return nil, false
		}
	}
	raw, err := json.Marshal(value)
	return raw, err == nil
}

// moveOne moves an issue with its sub-tasks. had is the parent that it had when the
// job began, or nil.
func moveOne(ctx context.Context, tx pgx.Tx, u auth.User, id int64, to destination, had *int64) error {
	name := strconv.FormatInt(id, 10)
	before, err := findNamed(ctx, tx, u, name)
	if err != nil {
		return err
	}
	if err := lockProjects(ctx, tx, u, before.projectID, to.Project); err != nil {
		return err
	}
	from, err := access.RequireOnIssue(ctx, tx, u.AccountID, before.projectID, id, access.MoveIssues)
	if err != nil {
		return err
	}
	// Within the project this is an edit, and so is replacing what is there.
	replaces := false
	for _, v := range to.Fields {
		replaces = replaces || !v.Retain
	}
	if (before.projectID == to.Project || replaces) && !from.Can(access.EditIssues) {
		return access.Forbidden
	}
	grants, err := access.Require(ctx, tx, u.AccountID, to.Project, access.CreateIssues)
	var known *httpapi.Error
	if errors.As(err, &known) && known.Status == http.StatusNotFound {
		return access.Forbidden // it is the project that is missing, not the issue
	}
	if err != nil {
		return err
	}
	if _, err := fields.LockScreens(ctx, tx); err != nil {
		return err
	}
	if err := lockWorkflow(ctx, tx, u, to.Project); err != nil {
		return err
	}
	if before, err = findNamed(ctx, tx, u, name); err != nil {
		return err
	}
	target := issue{id: id, projectID: to.Project}
	if err := target.readOffered(ctx, tx, u); err != nil {
		return err
	}
	var ok bool
	if target.kind, ok = metadata.FindType(target.offered, strconv.Itoa(to.Type), ""); !ok {
		return cannotMove("type")
	}
	leaving := before.projectID != to.Project
	if leaving || target.kind.Level != before.kind.Level {
		if err := before.refuseHidden(ctx, tx, u, leaving); err != nil {
			return err
		}
	}
	var below []issue
	if before.kind.Level == metadata.StandardLevel {
		if below, err = List(ctx, tx, u, "AND i.parent_id = $2 AND "+Follows("i")+" ORDER BY i.rank, i.id", id); err != nil {
			return err
		}
	}
	if target.kind.Level != before.kind.Level && len(below) > 0 {
		return cannotMove("type")
	}
	if before.kind.Level == metadata.EpicLevel && (leaving || target.kind.Level != before.kind.Level) {
		// Those that move too get it back when their turn comes.
		if err := before.releaseChildren(ctx, tx, u); err != nil {
			return err
		}
	}
	if target.parent, err = target.newParent(ctx, tx, u, to.Parent, had, before.parent); err != nil {
		return err
	}
	moved, err := relocate(ctx, tx, u, grants, before, target, to, nil)
	if err != nil || !leaving {
		return err
	}
	follow := destination{Project: to.Project, Statuses: to.Statuses, Fields: map[string]movedValue{}}
	if level, ok := to.Fields["security"]; ok {
		follow.Fields["security"] = level
	}
	for _, sub := range below {
		next := issue{id: sub.id, projectID: to.Project, offered: target.offered, parent: &id}
		if next.kind, ok = metadata.FindType(target.offered, strconv.Itoa(sub.kind.ID), ""); !ok {
			n := slices.IndexFunc(target.offered, func(t metadata.Type) bool { return t.Level == metadata.SubtaskLevel })
			if n < 0 {
				return cannotMove("type")
			}
			next.kind = target.offered[n]
		}
		if _, err := relocate(ctx, tx, u, grants, sub, next, follow, &moved); err != nil {
			return err
		}
	}
	return nil
}

// refuseHidden stops a move if u can't see all of the issue. A hidden epic below or
// above doesn't come along, so it doesn't matter. Comments and work do only when the
// issue is leaving: the new project's roles could show them to u and to others.
func (i issue) refuseHidden(ctx context.Context, tx pgx.Tx, u auth.User, leaving bool) error {
	family := "(i.id = $1 OR i.parent_id = $1 AND " + Follows("i") + ")"
	limited := func(table string) string {
		return "EXISTS (SELECT 1 FROM " + table + " c JOIN issues i ON i.id = c.issue_id WHERE " + family + " AND " + access.VisibleIssue("i", "$2") + " AND NOT " + access.VisibleComment("c", "i", "$2") + ")"
	}
	var hidden bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM issues i WHERE "+family+" AND NOT "+access.VisibleIssue("i", "$2")+") OR $3 AND ("+limited("comments")+" OR "+limited("worklogs")+")",
		i.id, u.AccountID, leaving).Scan(&hidden)
	if err == nil && hidden {
		return cannotMove("hidden")
	}
	return err
}

// newParent returns the parent that i gets: the chosen one, or else the first of the
// former ones that is in the project now and fits.
func (i issue) newParent(ctx context.Context, tx pgx.Tx, u auth.User, chosen int64, former ...*int64) (*int64, error) {
	if chosen != 0 {
		former = []*int64{&chosen}
	}
	for _, id := range former {
		if id == nil {
			continue
		}
		parent, err := findNamed(ctx, tx, u, strconv.FormatInt(*id, 10))
		if err != nil && !errors.Is(err, errNotFound) {
			return nil, err
		}
		if err == nil && parent.archived.at == nil && i.wrongParent(parent) == "" {
			return &parent.id, nil
		}
	}
	if chosen != 0 || i.kind.Level == metadata.SubtaskLevel {
		return nil, cannotMove("parent")
	}
	return nil, nil
}

// relocate saves one issue. target has its new project, type and parent. above is
// the parent that it follows, already moved, or nil for the issue that u chose.
func relocate(ctx context.Context, tx pgx.Tx, u auth.User, grants access.Grants, before, target issue, to destination, above *issue) (issue, error) {
	i := before
	i.projectID, i.kind, i.parent, i.offered = target.projectID, target.kind, target.parent, target.offered
	i.labels = slices.Clone(before.labels)
	leaving := i.projectID != before.projectID
	if err := i.readPriorities(ctx, tx, u); err != nil {
		return i, err
	}
	if p, ok := metadata.FindPriority(i.priorities, strconv.Itoa(i.priority.ID), ""); ok {
		i.priority = p
	} else {
		i.priority = metadata.FirstPriority(i.priorities)
	}
	if err := before.readLists(ctx, tx, u); err != nil {
		return i, err
	}
	i.components, i.versions, i.fixVersions = before.components, before.versions, before.fixVersions
	if leaving {
		parts, err := components.Read(ctx, tx, u.AccountID, "c.project_id = $2", i.projectID)
		if err != nil {
			return i, err
		}
		shipped, err := versions.Read(ctx, tx, u.AccountID, "v.project_id = $2", i.projectID)
		if err != nil {
			return i, err
		}
		i.components, i.versions, i.fixVersions = sameNames(before.components, parts), sameNames(before.versions, shipped), sameNames(before.fixVersions, shipped)
		i.sprint = nil
		i.hasSprints = true // no entry about the place on a board, only one about the sprint
	}

	in, custom := input{Fields: map[string]json.RawMessage{}}, map[string]movedValue{}
	for id, v := range to.Fields {
		switch {
		case strings.HasPrefix(id, "customfield_"):
			custom[id] = v
		case id != "security" && (!v.Retain || i.lacks(id)):
			in.Fields[id] = v.Value
		}
	}
	if above == nil {
		if err := i.checkGiven(ctx, tx, u, to.Fields); err != nil {
			return i, err
		}
	}
	if in.Fields["timetracking"] != nil && !grants.Can(access.EditIssues) {
		return i, access.Forbidden
	}
	if err := invalid(i.apply(in, nil)); err != nil {
		return i, err
	}
	if err := i.settleComponents(ctx, tx, u); err != nil {
		return i, err
	}
	if err := i.settleVersions(ctx, tx, u); err != nil {
		return i, err
	}
	if wrong, err := i.checkPeople(ctx, tx, before, u.AccountID, grants, in.assigns()); err != nil {
		return i, err
	} else if err := invalid(wrong); err != nil {
		return i, err
	}
	if err := CheckPictures(ctx, tx, u, i.id, "description", i.description, before.description); err != nil {
		return i, err
	}
	if err := i.moveLevel(ctx, tx, u, grants, leaving, to, above); err != nil {
		return i, err
	}
	if leaving && i.assignee != nil {
		can, err := i.canStay(ctx, tx, u)
		if err != nil {
			return i, err
		}
		if !can {
			// Now there is room for the one that was given in case nobody is left.
			i.assignee = nil
			next, given := to.Fields["assignee"]
			if given && !in.assigns() {
				if err := invalid(i.apply(input{Fields: map[string]json.RawMessage{"assignee": next.Value}}, nil)); err != nil {
					return i, err
				}
				if wrong, err := i.checkPeople(ctx, tx, before, u.AccountID, grants, true); err != nil {
					return i, err
				} else if err := invalid(wrong); err != nil {
					return i, err
				}
				if can, err = i.canStay(ctx, tx, u); err != nil {
					return i, err
				}
			}
			if given && !can {
				return i, httpapi.Invalid(map[string]string{"assignee": "Choose someone who can see this issue."})
			}
		}
		// u might have seen it only as its assignee.
		if ok, err := i.canSee(ctx, tx, u.AccountID); err != nil {
			return i, err
		} else if !ok {
			return i, cannotMove("security")
		}
	}
	if err := i.moveStatus(ctx, tx, u, to, above != nil); err != nil {
		return i, err
	}
	if err := i.settleResolution(ctx, tx); err != nil {
		return i, err
	}
	i.inBacklog = i.inBacklog && i.status.Category == metadata.ToDo
	if err := i.saveMoved(ctx, tx, u, before); err != nil {
		return i, err
	}
	if err := i.saveResolution(ctx, tx); err != nil {
		return i, err
	}

	var extra []Change
	add := func(more []Change, err error) error { extra = append(extra, more...); return err }
	if leaving {
		extra = append(extra, Change{Field: "Key", FromText: before.key(), ToText: i.key()})
		if before.sprint != nil {
			extra = append(extra, sprintChange(&Sprint{ID: *before.sprint, Name: before.sprintName}, nil))
		}
	}
	if err := add(parentChanges(ctx, tx, u, before.parent, i.parent)); err != nil {
		return i, err
	}
	if err := add(i.saveComponents(ctx, tx, before.components)); err != nil {
		return i, err
	}
	if err := add(i.saveVersions(ctx, tx, before)); err != nil {
		return i, err
	}
	if err := add(i.moveCustom(ctx, tx, u, before.projectID, custom)); err != nil {
		return i, err
	}
	if above == nil {
		if err := i.checkRequired(ctx, tx, u); err != nil {
			return i, err
		}
	}
	changes, err := i.changesFrom(ctx, tx, before)
	if err != nil {
		return i, err
	}
	change, err := Record(ctx, tx, i.id, u, append(extra, changes...)...)
	if err != nil || above != nil || change == 0 {
		return i, err
	}
	event := notifications.Event{ChangeID: change, Updated: true, Status: i.status.ID != before.status.ID}
	if deref(i.assignee) != deref(before.assignee) {
		event.Assignee, event.Unassigned = deref(i.assignee), i.assignee == nil
	}
	return i, notifications.Send(ctx, tx, u.AccountID, i.id, event)
}

// readLists reads the components and versions, which List leaves out.
func (i *issue) readLists(ctx context.Context, tx pgx.Tx, u auth.User) error {
	parts, err := componentsOf(ctx, tx, u, []issue{*i})
	if err != nil {
		return err
	}
	has, err := versionsOf(ctx, tx, u, []issue{*i})
	i.components, i.versions, i.fixVersions = parts[i.id], has[i.id].affected, has[i.id].fixing
	return err
}

// sameNames returns those of offered that are called like one that the issue had.
func sameNames[T listed](had, offered []T) []T {
	return slices.DeleteFunc(slices.Clone(offered), func(o T) bool {
		_, name := o.Key()
		return !slices.ContainsFunc(had, func(h T) bool { _, old := h.Key(); return strings.EqualFold(old, name) })
	})
}

// moveLevel keeps a security level that the new project has too. It never opens an
// issue to more people without being asked to.
func (i *issue) moveLevel(ctx context.Context, tx pgx.Tx, u auth.User, grants access.Grants, leaving bool, to destination, above *issue) error {
	type level struct {
		ID, Name, Description string
		Usual                 bool
	}
	rows, err := tx.Query(ctx, `SELECT l.id::text, l.name, l.description, l.is_default FROM security_levels l JOIN projects p ON p.security_scheme_id = l.scheme_id
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2))`, i.projectID, u.AccountID)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[level])
	if err != nil {
		return err
	}
	had := i.level
	kept := slices.ContainsFunc(all, func(l level) bool { return l.ID == had })
	chosen, given := to.Fields["security"]
	// For a sub-task the choice only counts if its own level is lost.
	given = given && !(kept && (chosen.Retain || above != nil)) && (above == nil || had != "")
	next := had
	switch {
	case given:
		if !grants.Can(access.SetIssueSecurity) {
			return access.Forbidden
		}
		if message := setSecurity(i, chosen.Value); message != "" {
			return cannotMove("security")
		}
		next = i.level
	case kept || !leaving:
	case above != nil && (had == "" || above.level != ""):
		next = above.level
	default:
		n := slices.IndexFunc(all, func(l level) bool { return l.Usual })
		if n < 0 && had != "" {
			return cannotMove("security")
		}
		if n >= 0 {
			next = all[n].ID
		}
	}
	i.level, i.levelName, i.levelDescription = "", "", ""
	if next != "" {
		n := slices.IndexFunc(all, func(l level) bool { return l.ID == next })
		if n < 0 {
			return cannotMove("security")
		}
		i.level, i.levelName, i.levelDescription = all[n].ID, all[n].Name, all[n].Description
	}
	ok, err := i.canSee(ctx, tx, u.AccountID)
	if err == nil && !ok {
		return cannotMove("security")
	}
	return err
}

// moveStatus keeps a status that the new workflow has too.
func (i *issue) moveStatus(ctx context.Context, tx pgx.Tx, u auth.User, to destination, following bool) error {
	byType, err := metadata.TypeStatuses(ctx, tx, u.AccountID, i.projectID, []int{i.kind.ID})
	if err != nil {
		return err
	}
	find := func(id string) bool {
		n := slices.IndexFunc(byType[i.kind.ID], func(s metadata.Status) bool { return strconv.Itoa(s.ID) == id })
		if n >= 0 {
			i.status = byType[i.kind.ID][n]
		}
		return n >= 0
	}
	old := strconv.Itoa(i.status.ID)
	switch chosen, given := to.Statuses[old]; {
	case find(old), given && find(chosen):
		return nil
	case following:
		return i.changeWorkflow(ctx, tx, u, "")
	case !given && to.InferStatus:
		i.status, err = i.initialStatus(ctx, tx, u)
		return err
	}
	return cannotMove("status")
}

// saveMoved gives the issue its key in the new project and saves what is in its row.
func (i *issue) saveMoved(ctx context.Context, tx pgx.Tx, u auth.User, before issue) error {
	leaving := i.projectID != before.projectID
	if leaving {
		// An issue that comes back has its old number again.
		err := tx.QueryRow(ctx, `DELETE FROM former_issue_keys WHERE project_id = $1 AND issue_id = $2 AND project_id IN (SELECT visible_projects($3)) RETURNING number`,
			i.projectID, i.id, u.AccountID).Scan(&i.number)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `UPDATE projects SET last_issue_number = last_issue_number + 1 WHERE id = $1 AND deleted_at IS NULL
				AND id IN (SELECT visible_projects($2)) RETURNING last_issue_number`, i.projectID, u.AccountID).Scan(&i.number)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO former_issue_keys (project_id, number, issue_id) SELECT i.project_id, i.number, i.id
			FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2"), i.id, u.AccountID); err != nil {
			return err
		}
		i.rank = InitialRank(i.number)
	}
	err := tx.QueryRow(ctx, `UPDATE issues i SET project_id = $2, number = $3, rank = $4, sprint_id = $5, in_backlog = $6, parent_id = $7,
			level_id = nullif($8::text, '')::bigint, original_estimate = $19, remaining_estimate = $20, type_id = $9, status_id = $10, priority_id = $11, summary = $12, description = $13,
			assignee_account_id = $14, reporter_account_id = $15, labels = $16, due_date = $17, updated_at = clock_timestamp()
		FROM projects p WHERE p.id = $2 AND p.id IN (SELECT visible_projects($18)) AND i.id = $1 AND `+access.VisibleIssue("i", "$18")+`
		RETURNING p.key, p.name`,
		i.id, i.projectID, i.number, i.rank, i.sprint, i.inBacklog, i.parent, i.level, i.kind.ID, i.status.ID, i.priority.ID, i.summary, i.description,
		i.assignee, i.reporter, i.labels, i.due, u.AccountID, i.original, i.remaining).Scan(&i.projectKey, &i.projectName)
	if err != nil {
		return err
	}
	if i.follows() && (before.parent == nil || *before.parent != *i.parent) {
		return i.joinFamily(ctx, tx, u)
	}
	if leaving {
		return toTheEnd(ctx, tx, u, i.projectID, []int64{i.id})
	}
	return nil
}

// canStay tells whether the assignee can have the issue in the new project.
func (i issue) canStay(ctx context.Context, tx pgx.Tx, u auth.User) (bool, error) {
	if i.assignee == nil {
		return true, nil
	}
	can, err := i.canAssign(ctx, tx, u.AccountID, *i.assignee)
	if err != nil || !can {
		return false, err
	}
	return i.canSee(ctx, tx, *i.assignee)
}

// checkGiven refuses values for fields that the form for new issues doesn't have.
func (i issue) checkGiven(ctx context.Context, tx pgx.Tx, u auth.User, given map[string]movedValue) error {
	if len(given) == 0 {
		return nil
	}
	screen, err := fields.Form(ctx, tx, u.AccountID, i.projectID, i.kind.ID, "", operation(true))
	if err != nil {
		return err
	}
	wrong := map[string]string{}
	for id := range given {
		if id != "security" && id != "summary" && !slices.ContainsFunc(screen, func(f fields.ScreenField) bool { return f.Key == id && f.Create }) {
			wrong[id] = "This field isn't on the form."
		}
	}
	return invalid(wrong)
}

// moveCustom gives the values of custom fields that the move brings. A choice becomes
// the one with the same text in the new project. One that isn't there is set aside
// until the issue returns. Other values stay as they are, also those of fields that
// the new project doesn't show.
func (i issue) moveCustom(ctx context.Context, tx pgx.Tx, u auth.User, from int64, given map[string]movedValue) ([]Change, error) {
	if _, err := tx.Exec(ctx, `UPDATE custom_values v SET option_id = next.id
		FROM issues i, custom_options old, custom_options next
		WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+` AND v.issue_id = i.id AND old.id = v.option_id
			AND next.field_id = v.field_id AND next.folded = old.folded AND next.context_id <> old.context_id
			AND next.context_id IN (SELECT c.id FROM field_scope(v.field_id, i.project_id) c WHERE cardinality(c.type_ids) = 0 OR i.type_id = ANY(c.type_ids))`,
		i.id, u.AccountID); err != nil {
		return nil, err
	}
	if from != i.projectID {
		if _, err := tx.Exec(ctx, `WITH gone AS (DELETE FROM custom_values v USING issues i, custom_options o
				WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+` AND v.issue_id = i.id AND o.id = v.option_id AND `+fields.Exists("v.field_id", "i")+`
				AND (o.context_id IS NULL OR o.context_id NOT IN (SELECT field_context(v.field_id, i.project_id, i.type_id)))
				RETURNING v.issue_id, v.field_id, v.position, v.option_id)
			INSERT INTO set_aside_choices (project_id, issue_id, field_id, position, option_id) SELECT $3, * FROM gone`,
			i.id, u.AccountID, from); err != nil {
			return nil, err
		}
		if err := i.returnChoices(ctx, tx, u); err != nil {
			return nil, err
		}
	}
	if len(given) == 0 {
		return nil, nil
	}
	has, err := i.filled(ctx, tx, u, slices.Collect(maps.Keys(given)))
	if err != nil {
		return nil, err
	}
	values := map[string]json.RawMessage{}
	for id, v := range given {
		if !v.Retain || !has[id] {
			values[id] = v.Value
		}
	}
	changed, err := i.readCustom(ctx, tx, u, values, nil)
	if err != nil {
		return nil, err
	}
	return i.saveCustom(ctx, tx, u, changed)
}

// returnChoices gives back what was set aside when the issue left this project. A
// field for one choice keeps the one that it got since.
func (i issue) returnChoices(ctx context.Context, tx pgx.Tx, u auth.User) error {
	_, err := tx.Exec(ctx, `WITH back AS (DELETE FROM set_aside_choices s USING issues i
			WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+` AND s.issue_id = i.id AND s.project_id = i.project_id
			RETURNING s.issue_id, s.field_id, s.position, s.option_id)
		INSERT INTO custom_values (issue_id, field_id, position, option_id) 
			SELECT b.issue_id, b.field_id, b.position + 1 + coalesce((SELECT max(v.position) FROM custom_values v WHERE v.issue_id = b.issue_id AND v.field_id = b.field_id), -1), b.option_id
			FROM back b JOIN custom_fields f ON f.id = b.field_id
			WHERE NOT EXISTS (SELECT 1 FROM custom_values v WHERE v.issue_id = b.issue_id AND v.field_id = b.field_id
				AND (f.kind <> 'multiselect' OR v.option_id = b.option_id))`, i.id, u.AccountID)
	return err
}

// checkRequired refuses an issue without a value that a new one would need.
func (i issue) checkRequired(ctx context.Context, tx pgx.Tx, u auth.User) error {
	screen, err := fields.Form(ctx, tx, u.AccountID, i.projectID, i.kind.ID, "", operation(true))
	if err != nil {
		return err
	}
	var custom []string
	for _, f := range screen {
		switch {
		case !f.Create || !f.Required:
		case strings.HasPrefix(f.Key, "customfield_"):
			custom = append(custom, f.Key)
		case i.lacks(f.Key):
			return cannotMove("required")
		}
	}
	has, err := i.filled(ctx, tx, u, custom)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(custom, func(id string) bool { return !has[id] }) {
		return cannotMove("required")
	}
	return nil
}
