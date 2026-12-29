package jira

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/issues"
)

type definitions struct {
	fields map[string]fields.Field
	sprint string
	// computed fields say nothing that a person entered, or what another field says too
	computed map[string]bool
}

func (c *Client) definitions(ctx context.Context) (definitions, error) {
	var list []struct {
		ID, Name string
		Schema   struct{ Custom string }
	}
	d := definitions{fields: map[string]fields.Field{}, computed: map[string]bool{}}
	if err := c.read(ctx, platform+"field", nil, nil, &list); err != nil {
		return d, err
	}
	const prefix = "com.atlassian.jira.plugin.system.customfieldtypes:"
	for _, f := range list {
		if !strings.HasPrefix(f.ID, "customfield_") {
			continue
		}
		kind := fields.Kind(f.Schema.Custom)
		switch f.Schema.Custom {
		case prefix + "radiobuttons":
			kind = "select"
		case prefix + "multicheckboxes":
			kind = "multiselect"
		case "com.pyxis.greenhopper.jira:gh-sprint":
			d.sprint = f.ID
		case "com.pyxis.greenhopper.jira:gh-lexo-rank",
			"com.pyxis.greenhopper.jira:gh-epic-link", // the parent
			"com.pyxis.greenhopper.jira:gh-epic-status", "com.pyxis.greenhopper.jira:gh-epic-color", "com.pyxis.greenhopper.jira:jsw-issue-color",
			"com.atlassian.jira.ext.charting:timeinstatus", "com.atlassian.jira.ext.charting:firstresponsedate",
			"com.atlassian.jira.plugins.jira-development-integration-plugin:devsummarycf":
			d.computed[f.ID] = true
		}
		if kind != "" {
			d.fields[f.ID] = fields.Field{Name: f.Name, Kind: kind}
		}
	}
	return d, nil
}

func (p *importProject) saveFields(ctx context.Context, tx pgx.Tx, rows []*pageIssue, b *pgx.Batch) error {
	used := map[string]fields.Field{}
	for _, i := range rows {
		for id := range i.custom {
			if f, ok := p.defs.fields[id]; ok {
				used[id] = f
			}
		}
		for _, h := range i.history {
			for _, item := range h.Items {
				if f, ok := p.defs.fields[item.key()]; ok {
					used[item.key()] = f
				}
			}
		}
	}
	if len(used) == 0 {
		return nil
	}
	// Serialize matching with field creation, renames and trash in the API's lock order.
	if _, err := tx.Exec(ctx, "SELECT version FROM screen_revision FOR UPDATE"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "LOCK TABLE custom_fields IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	local := map[string]fields.Field{}
	for _, id := range slices.Sorted(maps.Keys(used)) {
		f, err := p.mapField(ctx, tx, id, used[id])
		if errors.Is(err, pgx.ErrNoRows) {
			p.add(behind, "Custom fields above the server limit", 1, "")
			continue
		}
		if err != nil {
			return err
		}
		local[id] = f
	}
	for _, i := range rows {
		seen := map[int64]bool{}
		for _, id := range slices.Sorted(maps.Keys(i.custom)) {
			f, ok := local[id]
			if !ok {
				continue
			}
			if seen[f.ID] {
				p.add(behind, "Values mapped to the same custom field", 1, i.Key)
				continue
			}
			seen[f.ID] = true
			if err := p.saveValue(ctx, tx, b, i, f, i.custom[id]); err != nil {
				return err
			}
		}
		for _, h := range i.history {
			for n := range h.Items {
				item := &h.Items[n]
				f, ok := local[item.key()]
				if !ok {
					continue
				}
				c := &issues.Change{Field: f.Name, FieldID: f.Key()}
				item.custom = c
				p.add(comes, "History items with author and date", 1, i.Key)
				var err error
				c.From, c.FromText, err = p.historyValue(ctx, tx, i.Key, f, item.From, item.FromString)
				if err != nil {
					return err
				}
				c.To, c.ToText, err = p.historyValue(ctx, tx, i.Key, f, item.To, item.ToString)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (p *importProject) mapField(ctx context.Context, tx pgx.Tx, id string, f fields.Field) (fields.Field, error) {
	original := f.Name
	base := shorten(strings.TrimSpace(original), 255)
	if base == "" {
		base = shorten(id, 255)
	}
	// Every issue needs a place for its values, so the field has to exist for all types.
	err := tx.QueryRow(ctx, `SELECT f.id,f.name FROM custom_fields f
 LEFT JOIN jira_ids j ON j.site=$1 AND j.kind='field' AND j.jira_id=$2 AND j.local_id=f.id::text
 WHERE NOT f.trashed AND f.kind=$3 AND (j.local_id IS NOT NULL OR lower(f.name)=lower($4))
 AND EXISTS (SELECT 1 FROM field_scope(f.id,$5) AS here WHERE here.type_ids='{}')
 ORDER BY j.local_id IS NULL,f.id LIMIT 1 FOR UPDATE OF f`, p.site, id, f.Kind, base, p.id).Scan(&f.ID, &f.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		f.Name = base
		for n := 2; ; n++ {
			var taken bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM custom_fields WHERE NOT trashed AND lower(name)=lower($1))", f.Name).Scan(&taken); err != nil {
				return f, err
			}
			if !taken {
				break
			}
			suffix := " " + strconv.Itoa(n)
			f.Name = shorten(base, 255-len(suffix)) + suffix
		}
		err = fields.Create(ctx, tx, &f, nil)
	}
	if err != nil {
		return f, err
	}
	if original != f.Name {
		p.add(changes, "Custom field names adjusted", 1, "")
	}
	_, err = tx.Exec(ctx, `INSERT INTO jira_ids(site,kind,jira_id,local_id) VALUES ($1,'field',$2,$3)
 ON CONFLICT(site,kind,jira_id) DO UPDATE SET local_id=excluded.local_id WHERE jira_ids.local_id<>excluded.local_id`, p.site, id, strconv.FormatInt(f.ID, 10))
	return f, err
}

func (r *report) optionLabel(key, label string) string {
	value := shorten(strings.TrimSpace(label), 255)
	if value != label {
		r.add(changes, "Option labels adjusted", 1, key)
	}
	return value
}

// The field row is locked against option edits for the page.
func (p *importProject) option(ctx context.Context, tx pgx.Tx, key string, f fields.Field, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM custom_options
 WHERE field_id=$1 AND folded=lower($2) AND context_id IN (SELECT field_context($1,$3,NULL))`, f.ID, value, p.id).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO custom_options(field_id,context_id,value,position)
 SELECT $1,here.id,$2,coalesce(max(o.position),0)+1 FROM field_context($1,$3,NULL) AS here(id) LEFT JOIN custom_options o ON o.context_id=here.id
 GROUP BY here.id HAVING count(o.id)<1000 RETURNING id::text`, f.ID, value, p.id).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			p.add(behind, "Options above the server limit", 1, key)
			return "", nil
		}
	}
	return id, err
}

func (p *importProject) historyValue(ctx context.Context, tx pgx.Tx, key string, f fields.Field, id, text string) (string, string, error) {
	if f.Kind == "textarea" {
		return "", "", nil
	}
	if f.Kind == "datetime" {
		// Without an offset the text could mean any time zone, so it stays as it is.
		for _, s := range []string{id, text} {
			if t, ok := issues.ParseMoment(s); ok {
				exact, label := issues.MomentHistory(t)
				return exact, label, nil
			}
		}
	}
	if text == "" {
		if f.Kind == "userpicker" || f.Kind == "multiuserpicker" {
			return p.accounts[id], "", nil
		}
		return "", id, nil
	}
	if !f.Choices() && f.Kind != "userpicker" && f.Kind != "multiuserpicker" {
		return "", text, nil
	}
	ids, labels := []string{id}, []string{text}
	if f.Multiple() {
		ids, labels = strings.Split(id, ","), strings.Split(text, ",")
		if len(ids) != len(labels) {
			p.add(changes, "List changes kept as text", 1, key)
			return "", text, nil
		}
	}
	for n, remote := range ids {
		if f.Choices() {
			local, err := p.option(ctx, tx, key, f, p.optionLabel(key, labels[n]))
			if err != nil {
				return "", "", err
			}
			ids[n] = local
		} else {
			ids[n] = p.accounts[strings.TrimSpace(remote)]
		}
		if ids[n] == "" {
			return "", text, nil
		}
	}
	return strings.Join(ids, ", "), text, nil
}

// Keep decimal digits, option labels and remote account IDs until the page is saved.
func (r *report) fieldValues(key string, f fields.Field, raw json.RawMessage) []string {
	parts := []json.RawMessage{raw}
	if f.Multiple() && json.Unmarshal(raw, &parts) != nil {
		r.add(behind, "Invalid custom field values", 1, key)
		return nil
	}
	var values []string
	for _, part := range parts {
		var value string
		switch f.Kind {
		case "textfield":
			var text string
			if json.Unmarshal(part, &text) == nil {
				value = shorten(text, 255)
				if value != text {
					r.add(changes, "Short text values shortened", 1, key)
				}
			}
		case "textarea":
			r.document(key, part)
			value = string(part)
		case "float":
			value, _ = issues.Decimal(string(part))
		case "datepicker":
			var day string
			if json.Unmarshal(part, &day) == nil {
				if d, err := time.Parse(time.DateOnly, day); err == nil && d.Year() != 0 {
					value = day
				}
			}
		case "datetime":
			var text string
			if json.Unmarshal(part, &text) == nil {
				if t, ok := issues.ParseMoment(text); ok {
					value = t.Format(issues.TimeFormat)
				}
			}
		case "select", "multiselect":
			var ref struct{ Value string }
			if json.Unmarshal(part, &ref) == nil {
				value = r.optionLabel(key, ref.Value)
			}
		case "userpicker", "multiuserpicker":
			var user Person
			if json.Unmarshal(part, &user) == nil && user.AccountID != "-1" {
				r.people.add(user)
				value = user.AccountID
			}
		}
		if value == "" {
			r.add(behind, "Invalid custom field values", 1, key)
			continue
		}
		values = append(values, value)
	}
	return values
}

func (p *importProject) saveValue(ctx context.Context, tx pgx.Tx, b *pgx.Batch, i *pageIssue, f fields.Field, values []string) error {
	var column, cast string
	switch f.Kind {
	case "textfield":
		column = "short_text"
	case "textarea":
		column, cast = "document", "::jsonb"
	case "float":
		column, cast = "amount", "::numeric"
	case "datepicker":
		column, cast = "day", "::date"
	case "datetime":
		column, cast = "moment", "::timestamptz"
	case "select", "multiselect":
		column, cast = "option_id", "::bigint"
	case "userpicker", "multiuserpicker":
		column = "account_id"
	default:
		return invalid
	}
	seen := map[string]bool{}
	var saved []string
	for _, v := range values {
		switch f.Kind {
		case "textarea":
			v = string(p.documentText(json.RawMessage(v), false))
		case "select", "multiselect":
			var err error
			v, err = p.option(ctx, tx, i.Key, f, v)
			if err != nil {
				return err
			}
			if v == "" {
				continue
			}
		case "userpicker", "multiuserpicker":
			v = p.accounts[v]
			if v == "" {
				return changed
			}
		}
		if seen[v] {
			p.add(changes, "Duplicate custom field values removed", 1, i.Key)
			continue
		}
		seen[v] = true
		saved = append(saved, v)
	}
	if len(saved) > 0 {
		b.Queue(`INSERT INTO custom_values(issue_id,field_id,position,`+column+`)
 SELECT i.id,$2,a.pos,a.val`+cast+` FROM issues i CROSS JOIN unnest($3::text[]) WITH ORDINALITY a(val,pos)
 WHERE i.id=$1 AND `+access.VisibleIssue("i", "$4"), i.local, f.ID, saved, p.admin)
		p.add(comes, "Custom field values", 1, i.Key)
	}
	return nil
}
