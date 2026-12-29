package jql

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/occupysaas/gidora/internal/fields"
)

// The parser and the suggestions while typing share everything in this file, so
// that nothing is suggested that the parser would refuse.

var syntax = []string{"AND", "OR", "NOT", "ORDER", "BY", "ASC", "DESC", "IN", "IS", "WAS", "CHANGED"}

// Reserved lists the words that need quotes when they are meant as text.
var Reserved = append(slices.Clone(syntax), "EMPTY", "NULL")

var sprintFunctions = []string{"openSprints", "closedSprints", "futureSprints"}

var startFunctions = []string{"startOfDay", "startOfWeek", "startOfMonth", "startOfYear"}

// versionFunctions say whether a function stands for a list, and then can do without
// a project.
var versionFunctions = []struct {
	name string
	list bool
}{{"releasedVersions", true}, {"unreleasedVersions", true}, {"latestReleasedVersion", false}, {"earliestUnreleasedVersion", false}}

func isVersion(field Field) bool { return field == "fixVersion" || field == "affectedVersion" }

var names = []struct {
	text  string
	field Field
}{
	{"affectedVersion", "affectedVersion"}, {"assignee", "assignee"}, {"attachments", "attachments"}, {"component", "component"}, {"created", "created"}, {"createdDate", "created"},
	{"description", "description"}, {"due", "duedate"}, {"duedate", "duedate"}, {"fixVersion", "fixVersion"}, {"id", "key"}, {"issue", "key"},
	{"issuekey", "key"}, {"issuetype", "type"}, {"key", "key"}, {"labels", "labels"}, {"level", "level"},
	{"parent", "parent"}, {"priority", "priority"}, {"project", "project"}, {"reporter", "reporter"}, {"resolution", "resolution"},
	{"sprint", "sprint"}, {"status", "status"}, {"statusCategory", "statusCategory"}, {"summary", "summary"},
	{"text", "text"}, {"type", "type"}, {"updated", "updated"}, {"updatedDate", "updated"},
	{"originalEstimate", "originalEstimate"}, {"remainingEstimate", "remainingEstimate"}, {"timeSpent", "timeSpent"}, {"worklogAuthor", "worklogAuthor"}, {"worklogDate", "worklogDate"},
	{"voter", "voter"}, {"votes", "votes"}, {"watcher", "watcher"},
}

var builtins = func() map[string]Field {
	out := map[string]Field{}
	for _, n := range names {
		out[strings.ToLower(n.text)] = n.field
	}
	return out
}()

var reservedField = regexp.MustCompile(`^(cf\[[0-9]+\]|customfield_[0-9]+)$`)

// lookup returns every field that the name could mean.
func (c Catalog) lookup(text string) []Field {
	name := strings.ToLower(text)
	if field, ok := builtins[name]; ok {
		return []Field{field}
	}
	if _, ok := c.custom[Field(name)]; ok {
		return []Field{Field(name)}
	}
	var out []Field
	if !reservedField.MatchString(name) {
		for _, id := range c.byName[name] {
			out = append(out, Field(id))
		}
	}
	return out
}

// Find returns the one field with this name, which can be in quotes as in a query.
func (c Catalog) Find(name string) (Field, bool) {
	found := c.lookup(name)
	if len(found) == 0 {
		if tokens, err := lex(name); err == nil && tokens[0].kind == quoted && tokens[1].kind == end {
			found = c.lookup(tokens[0].text)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// Custom returns the definition of a custom field, or an empty one for a built-in field.
func (c Catalog) Custom(field Field) fields.Field { return c.custom[field] }

// Name is one way to write a field. Text can go into a query as it is.
type Name struct {
	Text   string
	Field  Field
	Custom fields.Field // has no ID for a built-in field
}

var plainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Names returns the built-in names and then one name for each custom field: its
// own, or its reference if that wouldn't find it.
func (c Catalog) Names() []Name {
	var out []Name
	for _, n := range names {
		out = append(out, Name{Text: n.text, Field: n.field})
	}
	custom := slices.SortedFunc(maps.Keys(c.custom), func(a, b Field) int {
		return cmp.Or(strings.Compare(strings.ToLower(c.custom[a].Name), strings.ToLower(c.custom[b].Name)), cmp.Compare(c.custom[a].ID, c.custom[b].ID))
	})
	for _, id := range custom {
		f := c.custom[id]
		text := f.Name
		// A query in one line can't contain a line break.
		if found := c.lookup(text); len(found) != 1 || found[0] != id || strings.ContainsAny(text, "\r\n") {
			text = string(id)
		} else if !plainName.MatchString(text) || slices.Contains(Reserved, strings.ToUpper(text)) {
			text = Quote(text)
		}
		out = append(out, Name{text, id, f})
	}
	return out
}

// Quote writes text so that the parser reads exactly this text.
func Quote(text string) string {
	return `"` + strings.NewReplacer(`"`, `\"`, `\`, `\\`).Replace(text) + `"`
}

// Function is one that this person can use. It returns what the field Of holds.
type Function struct {
	Name string
	List bool // can take the place of a list
	Of   Field
}

func (c Catalog) Functions() []Function {
	out := []Function{{"currentUser", false, "assignee"}}
	if c.canSeeMembers {
		out = append(out, Function{"membersOf", true, "assignee"})
	}
	out = append(out, Function{"linkedIssues", true, "key"})
	for _, name := range startFunctions {
		out = append(out, Function{name, false, "created"})
	}
	for _, name := range sprintFunctions {
		out = append(out, Function{name, true, "sprint"})
	}
	for _, f := range versionFunctions {
		out = append(out, Function{f.name, f.list, "fixVersion"})
	}
	return out
}

// Orderable says whether a query can sort by the field.
func (c Catalog) Orderable(field Field) bool {
	f := c.custom[field]
	return field != "worklogAuthor" && field != "worklogDate" && field != "attachments" && field != "text" && field != "parent" && field != "component" && !isVersion(field) && !f.Multiple() && f.Kind != "textarea"
}

// Operators returns the operators that the field takes.
func (c Catalog) Operators(field Field) []Operator {
	switch c.custom[field].Kind {
	case "textfield", "textarea":
		field = "description"
	case "float", "datepicker", "datetime":
		field = "duedate"
	case "select", "multiselect", "userpicker", "multiuserpicker":
		field = "assignee"
	}
	switch field {
	case "attachments":
		return []Operator{Is, IsNot}
	case "summary", "text":
		return []Operator{Match, NotMatch}
	case "description":
		return []Operator{Match, NotMatch, Is, IsNot}
	}
	ops := []Operator{Equal, NotEqual, In, NotIn}
	switch field {
	case "key", "priority", "created", "updated", "duedate", "votes", "originalEstimate", "remainingEstimate", "timeSpent", "worklogDate":
		ops = append(ops, Less, LessEqual, Greater, GreaterEqual)
	}
	switch field {
	case "originalEstimate", "remainingEstimate", "worklogAuthor", "worklogDate", "parent", "priority", "resolution", "assignee", "reporter", "watcher", "voter", "labels", "component", "fixVersion", "affectedVersion", "duedate", "sprint", "level":
		ops = append(ops, Is, IsNot)
	}
	return ops
}

func (c Catalog) person(field Field) bool {
	kind := c.custom[field].Kind
	return field == "assignee" || field == "reporter" || field == "watcher" || field == "worklogAuthor" || field == "voter" || kind == "userpicker" || kind == "multiuserpicker"
}
