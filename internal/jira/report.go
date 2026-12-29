package jira

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

const (
	comes   = "Comes over"
	changes = "Changes"
	behind  = "Stays behind"
)

type report struct {
	project    Project
	order      []Status
	members    map[string]bool
	importing  bool
	fileLimit  int64
	estimate   int
	people     people
	defs       definitions
	sprints    map[int64]*remoteSprint
	statuses   map[string]Status
	findings   map[string]*finding
	notes      []any // Fixed English strings or a note with arguments.
	limits     limits
	types      []metadata.Type     // that the project in Gidora offers
	priorities []metadata.Priority // that the project in Gidora offers
}

// kind returns the type for a type in Jira, and whether it has the same name.
func (r *report) kind(t issueType) (metadata.Type, bool) {
	if found, ok := metadata.FindType(r.types, "", t.Name); ok && (found.Level == metadata.SubtaskLevel) == t.Subtask {
		return found, true
	}
	level := metadata.StandardLevel
	if t.Subtask {
		level = metadata.SubtaskLevel
	} else if t.HierarchyLevel != nil && *t.HierarchyLevel == 1 {
		level = metadata.EpicLevel
	}
	if level != metadata.StandardLevel {
		for _, found := range r.types {
			if found.Level == level {
				return found, letters(found.Name) == letters(t.Name)
			}
		}
	}
	return r.standard(), false
}

// letters makes "Subtask" and "Sub-task" the same.
func letters(name string) string {
	return strings.ToLower(strings.Map(func(c rune) rune {
		if c == '-' || c == ' ' {
			return -1
		}
		return c
	}, name))
}

// standard is the type for issues whose own type doesn't exist here.
func (r *report) standard() metadata.Type {
	if t, ok := metadata.FindType(r.types, "", "Task"); ok && t.Level == metadata.StandardLevel {
		return t
	}
	return metadata.FirstType(r.types)
}

// place is kind for an issue, and says whether its parent can come over. A
// sub-task can't be without one.
func (r *report) place(i *Issue) (t metadata.Type, same, parent bool) {
	t, same = r.kind(i.Fields.IssueType)
	if p := i.Fields.Parent; p != nil && strings.HasPrefix(p.Key, r.project.Key+"-") {
		above, _ := r.kind(p.Fields.IssueType)
		parent = fits(t.Level, above.Level)
	}
	if t.Level == metadata.SubtaskLevel && !parent {
		return r.standard(), false, false
	}
	return t, same, parent
}

func fits(level, parent int) bool {
	return level == metadata.SubtaskLevel && parent == metadata.StandardLevel || level == metadata.StandardLevel && parent == metadata.EpicLevel
}

// priority returns the priority for a priority in Jira, and whether it has the
// same name. Without one by that name it is the project's default, or its first.
func (r *report) priority(name string) (metadata.Priority, bool) {
	p, same := metadata.FindPriority(r.priorities, "", name)
	if !same && len(r.priorities) > 0 {
		p = metadata.FirstPriority(r.priorities)
	}
	return p, same
}

type finding struct {
	section string
	count   int
	keys    []string
}

func (r *report) add(section, label string, n int, key string) {
	if n <= 0 {
		return
	}
	f := r.findings[label]
	if f == nil {
		f = &finding{section: section}
		r.findings[label] = f
	}
	f.count += n
	if key != "" && len(f.keys) < 5 && !slices.Contains(f.keys, key) {
		f.keys = append(f.keys, key)
	}
}

func (r *report) document(key string, raw json.RawMessage) {
	message, links := issues.InspectDocument(raw)
	r.add(changes, "Unsafe links removed", links, key)
	var doc any
	if json.Unmarshal(raw, &doc) == nil {
		pictures := 0
		issues.EachMedia(doc, func(map[string]any) { pictures++ })
		r.add(changes, "Pictures in texts shown by description only", pictures, key)
	}
	if message != "" {
		label := "Documents needing repair"
		if r.importing {
			label = "Documents converted to plain text"
		}
		r.add(changes, label, 1, key)
		return
	}
	for _, id := range issues.Mentioned(raw, nil) {
		r.people.add(Person{AccountID: id})
	}
}

func (r *report) issue(i *Issue) error {
	f, key := i.Fields, i.Key
	r.add(comes, "Issues keeping their original keys", 1, key)
	r.statuses[f.Status.ID] = f.Status
	r.people.add(f.Creator)
	r.people.add(f.Assignee)
	r.people.add(f.Reporter)
	for _, file := range f.Attachment {
		r.people.add(file.Author)
	}
	kind, same, parent := r.place(i)
	switch {
	case same:
		r.add(comes, "Issues keeping their type", 1, key)
	case kind.Name == "Task":
		r.add(changes, "Issues changed to Task with a type label", 1, key)
	default:
		r.add(changes, "Issues changed to another type with a type label", 1, key)
	}
	if priority, same := r.priority(f.Priority.Name); !same {
		if priority.Name == "Medium" {
			r.add(changes, "Issues with priority changed to Medium", 1, key)
		} else {
			r.add(changes, "Issues with priority changed to another priority", 1, key)
		}
	} else {
		r.add(comes, "Issues keeping their priority", 1, key)
	}
	if (category(f.Status) == metadata.Finished) != (strings.TrimSpace(f.Resolution.Name) != "") {
		r.add(changes, "Resolutions changed to follow status", 1, key)
	}
	if f.Security != nil {
		r.add(changes, "Secured issues limited to project administrators", 1, key)
	}
	if f.TimeTracking.OriginalEstimateSeconds != nil || f.TimeTracking.RemainingEstimateSeconds != nil {
		r.add(comes, "Time estimates", 1, key)
	}
	if f.Description != nil && string(f.Description) != "null" {
		r.add(comes, "Descriptions", 1, key)
		r.document(key, f.Description)
	}
	if f.Comment == nil {
		r.add(changes, "Issues without comment information", 1, key)
	}
	if !r.importing {
		for _, file := range f.Attachment {
			if r.fileLimit == 0 {
				break
			}
			if file.Size == nil || *file.Size < 0 {
				return invalid
			}
			if *file.Size > r.fileLimit {
				r.add(behind, "Files too large", 1, key)
			} else {
				r.add(comes, "Files (contents unchecked)", 1, key)
			}
		}
		r.add(comes, "Watches (identities unchecked)", f.Watches.WatchCount, key)
		r.add(comes, "Votes (identities unchecked)", f.Votes.Votes, key)
		// The last step of an import counts parents and links itself.
		if parent {
			r.add(comes, "Links to parent issues", 1, key)
		} else if f.Parent != nil {
			r.add(behind, "Parents in other projects or at another level", 1, key)
		}
		for _, l := range f.IssueLinks {
			switch other := cmp.Or(l.OutwardIssue, l.InwardIssue); {
			case other == nil:
			case !strings.HasPrefix(other.Key, r.project.Key+"-"):
				r.add(changes, "Links to other projects, added once both are imported", 1, key)
			case l.OutwardIssue != nil: // Jira lists it on the other issue too
				r.add(comes, "Links between issues", 1, key)
			}
		}
	}
	r.add(comes, "Component references", len(f.Components), key)
	r.add(comes, "Version references", len(f.Versions)+len(f.FixVersions), key)
	var raw struct{ Fields map[string]json.RawMessage }
	if json.Unmarshal(i.Raw, &raw) != nil {
		return invalid
	}
	i.custom = map[string][]string{}
	for id, v := range raw.Fields {
		if !strings.HasPrefix(id, "customfield_") || string(v) == "null" || string(v) == "[]" || string(v) == `""` {
			continue
		}
		if id == r.defs.sprint {
			if !r.importing {
				r.noteSprints(v, key)
			}
			continue
		}
		if r.defs.computed[id] {
			continue
		}
		def, ok := r.defs.fields[id]
		if !ok {
			r.add(behind, "Unsupported custom field values", 1, key)
			continue
		}
		if values := r.fieldValues(key, def, v); len(values) > 0 {
			i.custom[id] = values
			if !r.importing {
				r.add(comes, "Custom field values", 1, key)
			}
		}
	}
	return nil
}

// limits are the IDs of Gidora's roles and groups by type and lower case name.
type limits map[string]string

func (l limits) of(v *visibility) string {
	return l[v.Type+"/"+strings.ToLower(v.Value)]
}

// leaves says whether a comment stays in Jira, because nothing here has the
// same readers. Without its limit more people could read it.
func (r *report) leaves(c Comment) bool {
	return c.JsdPublic != nil && !*c.JsdPublic || c.Visibility != nil && r.limits.of(c.Visibility) == ""
}

func (r *report) comment(key string, c Comment) {
	r.people.add(c.Author)
	r.people.add(c.UpdateAuthor)
	if r.leaves(c) {
		r.add(behind, "Restricted comments", 1, key)
		return
	}
	if c.Visibility != nil {
		r.add(comes, "Comments for a role or group with the same name", 1, key)
	}
	r.add(comes, "Comments", 1, key)
	r.document(key, c.Body)
}

// worklog counts a work log and says whether it comes over, as for a comment.
func (r *report) worklog(key string, w Worklog) bool {
	if w.Visibility != nil {
		if r.limits.of(w.Visibility) == "" {
			r.add(behind, "Restricted work logs", 1, key)
			return false
		}
		r.add(comes, "Work logs for a role or group with the same name", 1, key)
	}
	r.people.add(w.Author)
	r.people.add(w.UpdateAuthor)
	r.add(comes, "Work logs", 1, key)
	if len(w.Comment) > 0 && string(w.Comment) != "null" {
		r.document(key, w.Comment)
	}
	return true
}

func (r *report) history(key string, h History) {
	r.people.add(h.Author)
	for _, item := range h.Items {
		field := item.key()
		if r.defs.computed[field] {
			continue
		}
		kind := r.defs.fields[field].Kind
		if field == "assignee" || field == "reporter" || kind == "userpicker" {
			r.people.add(Person{AccountID: item.From, DisplayName: item.FromString})
			r.people.add(Person{AccountID: item.To, DisplayName: item.ToString})
		}
		if kind == "multiuserpicker" {
			for _, id := range strings.Split(item.From+","+item.To, ",") {
				r.people.add(Person{AccountID: strings.TrimSpace(id)})
			}
		}
		switch field {
		case "Attachment", "attachment", "summary", "description", "issuetype", "priority", "status", "resolution", "labels", "duedate", "security", "assignee", "reporter":
		default:
			if kind == "" {
				r.add(behind, "Unsupported history items", 1, key)
				continue
			}
			if r.importing {
				continue
			}
		}
		r.add(comes, "History items with author and date", 1, key)
	}
}

func (r *report) print(ctx context.Context, key string, d comparison, out io.Writer) error {
	if err := r.compare(ctx, key, d); err != nil {
		return err
	}
	if !r.importing && r.findings["Issues keeping their original keys"] == nil {
		r.notes = append(r.notes, "No issues visible to this account.")
	}
	if !r.importing {
		r.notes = append(r.notes, "Web links are only read during the import.")
	}
	r.add(comes, "Statuses by name and category", len(r.statuses), "")
	r.add(comes, "People found", len(r.people), "")
	r.add(changes, "Workflows allowing every move", 1, "")
	var b strings.Builder
	if r.importing {
		fmt.Fprintf(&b, "\n%s imported (findings for this run)\n", key)
	} else {
		fmt.Fprintf(&b, "\n%s (Jira estimate: %d issues)\n", key, r.estimate)
	}
	fmt.Fprintln(&b, "Only visible records are counted. Even with browse permission, Jira can hide issues with security levels and restricted comments.")
	fmt.Fprintln(&b, "All projects share field names and choices, even when they come from restricted issues.")
	for _, note := range r.notes {
		fmt.Fprintln(&b, strings.Map(func(c rune) rune {
			if !unicode.IsPrint(c) {
				return ' '
			}
			return c
		}, english(note)))
	}
	labels := slices.Sorted(maps.Keys(r.findings))
	for _, section := range []string{comes, changes, behind} {
		fmt.Fprintln(&b, section)
		for _, label := range labels {
			f := r.findings[label]
			if f.section != section {
				continue
			}
			fmt.Fprintf(&b, "  %-54s %d", label, f.count)
			if len(f.keys) > 0 {
				fmt.Fprintf(&b, " (%s)", strings.Join(f.keys, ", "))
			}
			fmt.Fprintln(&b)
		}
		if section == changes {
			fmt.Fprintln(&b, "  Finished issues keep their resolution or get the default. Unmatched accounts start inactive. Direct members get the default role. The lead administers the project.")
		}
		if section == behind {
			fmt.Fprintln(&b, "  Workflow rules, schemes, permissions, filters, dashboards and automation.")
			fmt.Fprintln(&b, "  Whatever stays behind on an issue remains in its original JSON, apart from restricted comments and work logs.")
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}
