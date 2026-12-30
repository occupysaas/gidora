package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

func operation(create bool) string {
	if create {
		return "create"
	}
	return "edit"
}

func (i issue) checkScreen(ctx context.Context, tx pgx.Tx, u auth.User, in input, custom map[string]json.RawMessage, before issue) error {
	if _, err := fields.LockScreens(ctx, tx); err != nil {
		return err
	}
	creating := before.id == 0
	kind := before.kind.ID
	if creating {
		kind = i.kind.ID
	}
	screen, err := fields.Form(ctx, tx, u.AccountID, i.projectID, kind, in.screen, operation(creating))
	if err != nil {
		return err
	}
	moving := in.screen != ""
	allowed := map[string]bool{"security": !moving, "summary": !moving, "issuetype": !moving}
	var existing map[string]bool
	if moving {
		existing, err = i.existingRequired(ctx, tx, u, screen, custom)
		if err != nil {
			return err
		}
	}
	wrong := map[string]string{}
	for _, f := range screen {
		if creating && !f.Create || !creating && !f.Edit {
			continue
		}
		k := f.Key
		allowed[k] = true
		raw, given := in.Fields[k]
		if ops, ok := in.Update[k]; ok {
			for _, op := range ops {
				if v, set := op["set"]; set {
					raw = v
				}
			}
			given = raw != nil || (k == "labels" || listProblems[k] != "") && len(ops) > 0
		}
		if !f.Required || !creating && !moving && !given {
			continue
		}
		empty := !given
		switch k {
		case "assignee", "labels", "timetracking", "components", "versions", "fixVersions", "duedate", "description":
			empty = i.lacks(k)
		case "comment":
			empty = in.comment == nil
			if empty && !in.canComment {
				wrong[k] = "This move needs a comment, and you cannot comment on this issue."
				continue
			}
		case "resolution":
			// An issue that has one keeps it. Other moves have none to ask for.
			empty = i.status.Category == metadata.Finished && (isNull(raw) || !given && i.resolution.ID == 0)
		case "priority":
			empty = !given && !moving || isNull(raw)
		case "reporter":
			empty = empty && !moving && u.Administrator
		default:
			if existing[k] {
				continue
			}
			raw, given = custom[k] // with a default value
			var text string
			var list []json.RawMessage
			empty = !given || isNull(raw) || json.Unmarshal(raw, &text) == nil && strings.TrimSpace(text) == "" ||
				json.Unmarshal(raw, &list) == nil && len(list) == 0 || f.Kind == "textarea" && blankDocument(raw)
		}
		if empty {
			wrong[k] = "Enter a value for this required field."
		}
	}
	for k := range in.Fields {
		if !allowed[k] {
			wrong[k] = "This field is not on the form."
		}
	}
	for k := range in.Update {
		if !allowed[k] {
			wrong[k] = "This field is not on the form."
		}
	}
	return invalid(wrong)
}

// An unchanged value counts even if the choice is no longer offered.
func (i issue) existingRequired(ctx context.Context, tx pgx.Tx, u auth.User, screen []fields.ScreenField, changed map[string]json.RawMessage) (map[string]bool, error) {
	var keys []string
	for _, f := range screen {
		if f.Edit && f.Required && f.Kind != "" && changed[f.Key] == nil {
			keys = append(keys, f.Key)
		}
	}
	return i.filled(ctx, tx, u, keys)
}

// filled says which of these custom fields have a value.
func (i issue) filled(ctx context.Context, tx pgx.Tx, u auth.User, keys []string) (map[string]bool, error) {
	var ids []int64
	for _, key := range keys {
		id, err := strconv.ParseInt(strings.TrimPrefix(key, "customfield_"), 10, 64)
		if err != nil {
			return nil, httpapi.Invalid(map[string]string{key: "Choose an existing field."})
		}
		ids = append(ids, id)
	}
	rows, err := readValues(ctx, tx, u.AccountID, []int64{i.id}, ids)
	if err != nil {
		return nil, err
	}
	present := map[string]bool{}
	for id, list := range rows[i.id] {
		v := list[0]
		present["customfield_"+strconv.FormatInt(id, 10)] = (v.Text == nil || strings.TrimSpace(*v.Text) != "") && (v.Document == nil || !blankDocument(v.Document))
	}
	return present, nil
}

// lacks says whether a field that isn't a custom one is empty. Those that are never
// empty, such as the summary, count as filled.
func (i issue) lacks(key string) bool {
	switch key {
	case "assignee":
		return i.assignee == nil
	case "labels":
		return len(i.labels) == 0
	case "timetracking":
		return i.original == nil && i.remaining == nil
	case "components":
		return len(i.components) == 0
	case "versions":
		return len(i.versions) == 0
	case "fixVersions":
		return len(i.fixVersions) == 0
	case "duedate":
		return i.due == nil
	case "description":
		return blankDocument(i.description)
	}
	return false
}

func blankDocument(raw json.RawMessage) bool {
	var doc node
	if json.Unmarshal(raw, &doc) != nil {
		return true
	}
	var filled func(node) bool
	filled = func(n node) bool {
		return n.Type == "mention" || n.Type == "media" || n.Text != nil && strings.TrimSpace(*n.Text) != "" || slices.ContainsFunc(n.Content, filled)
	}
	return !filled(doc)
}

func (s *Service) onForm(ctx context.Context, u auth.User, all formFields, project int64, kind int, id int64, origin string) ([]api.FieldCreateMetadata, error) {
	create := id == 0
	screen, err := fields.Form(ctx, s.DB, u.AccountID, project, kind, "", operation(create))
	if err != nil {
		return nil, err
	}
	here, err := all.of(project, kind)
	if err != nil {
		return nil, err
	}
	return s.securityField(ctx, u, origin, project, id, formMetadata(here, screen, create, nil))
}

func formMetadata(all []api.FieldCreateMetadata, screen []fields.ScreenField, create bool, transition *move) []api.FieldCreateMetadata {
	byKey := map[string]api.FieldCreateMetadata{}
	for _, f := range all {
		byKey[*f.Key] = f
	}
	var out []api.FieldCreateMetadata
	if transition == nil {
		out = []api.FieldCreateMetadata{byKey["project"], byKey["issuetype"], byKey["summary"]}
		if parent, ok := byKey["parent"]; ok {
			out = append(out, parent)
		}
	}
	placed := false
	if create {
		out[0].Operations = &[]string{"set"}
	}
	for _, item := range screen {
		if create && !item.Create || !create && !item.Edit {
			continue
		}
		if transition != nil && item.Key == "assignee" && !transition.canAssign {
			continue
		}
		if transition != nil && item.Key == "resolution" && transition.target.Category != metadata.Finished {
			continue
		}
		if item.Key == "comment" {
			placed = true
			if !transition.canComment {
				continue
			}
		}
		if f, ok := byKey[item.Key]; ok {
			f.Required = &item.Required
			if item.Tab != "" {
				config := map[string]any{"tab": item.Tab}
				if f.Configuration != nil {
					for k, v := range *f.Configuration {
						config[k] = v
					}
				}
				f.Configuration = &config
			}
			out = append(out, f)
		}
	}
	// Every move takes a comment, also when its screen doesn't ask for one.
	if transition != nil && transition.canComment && !placed {
		out = append(out, byKey["comment"])
	}
	return out
}

// moveFields describes the fields that only moves have.
func moveFields(origin string, all []metadata.Resolution) []api.FieldCreateMetadata {
	field := func(key, name, kind string, operation string) api.FieldCreateMetadata {
		return api.FieldCreateMetadata{FieldId: &key, Key: &key, Name: &name, Required: new(bool), HasDefaultValue: new(bool),
			Operations: &[]string{operation}, Schema: &api.JsonTypeBean{Type: &kind, System: &key}}
	}
	comment, resolution := field("comment", "Comment", "comments-page", "add"), field("resolution", "Resolution", "resolution", "set")
	allowed := make([]any, len(all))
	for n, r := range all {
		allowed[n] = metadata.ResolutionAPI(r.Entry, origin)
	}
	resolution.AllowedValues = &allowed
	resolution.HasDefaultValue = new(true)
	resolution.DefaultValue = metadata.ResolutionAPI(metadata.DefaultResolution(all).Entry, origin)
	return []api.FieldCreateMetadata{comment, resolution}
}

// A Go map would sort the fields alphabetically on the wire.
func orderedFields(all []api.FieldCreateMetadata, edit bool) (json.RawMessage, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for j, f := range all {
		if j > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(*f.Key)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		if edit {
			f.FieldId = nil
		}
		if err := json.NewEncoder(&buf).Encode(f); err != nil {
			return nil, err
		}
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}
