package jql

import (
	"slices"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/fields"
)

func testCatalog(administrator bool) Catalog {
	var all []fields.Field
	add := func(name, kind string) {
		all = append(all, fields.Field{ID: int64(10001 + len(all)), Name: name, Kind: kind})
	}
	for _, kind := range []string{"textfield", "textarea", "float", "datepicker", "datetime", "select", "multiselect", "userpicker", "multiuserpicker"} {
		add("A "+kind, kind)
	}
	for _, name := range []string{"Summary", "Twice", "twice", "order", "Empty", `"quoted" \ (it)`, "cf[1]", "customfield_10001", "Größe", "two\nlines", "Plain"} {
		add(name, "float")
	}
	return NewCatalog(all, administrator)
}

// What the parser accepts and what the suggestions offer must stay the same.
func TestReference(t *testing.T) {
	c := testCatalog(true)
	names := c.Names()
	known := map[string]bool{}
	for _, n := range names {
		known[strings.ToLower(n.Text)] = true
		if found, ok := c.Find(n.Text); !ok || found != n.Field {
			t.Errorf("Find(%s) = %s, %v, want %s", n.Text, found, ok, n.Field)
		}
		allowed := c.Operators(n.Field)
		for _, op := range []Operator{Equal, NotEqual, Match, NotMatch, Less, LessEqual, Greater, GreaterEqual, In, NotIn, Is, IsNot, "WAS", "CHANGED"} {
			var input string
			accepted := false
			// Each field takes at least one of these if it takes the operator.
			for _, value := range []string{"x", "5", "2027-01-31", "EMPTY"} {
				if op == In || op == NotIn {
					value = "(" + value + ")"
				}
				input = n.Text + " " + string(op) + " " + value
				q, err := c.Parse("(" + input + ") AND " + input)
				accepted = accepted || err == nil && q.Where.Left.Field == n.Field
			}
			if accepted != slices.Contains(allowed, op) {
				t.Errorf("%s: accepted is %v", input, accepted)
			}
		}
		_, err := c.Parse("ORDER BY " + n.Text + ", " + n.Text + " DESC")
		if (err == nil) != c.Orderable(n.Field) {
			t.Errorf("sorting by %s: %v", n.Text, err)
		}
	}
	for name := range builtins {
		if !known[name] {
			t.Errorf("%s is missing", name)
		}
	}
	if len(names) != len(builtins)+len(c.custom) {
		t.Errorf("got %d names, want each once", len(names))
	}
	for field, want := range map[Field]string{
		"cf[10010]": "cf[10010]", "cf[10011]": "cf[10011]", "cf[10012]": "cf[10012]", "cf[10013]": `"order"`, "cf[10014]": `"Empty"`,
		"cf[10015]": `"\"quoted\" \\ (it)"`, "cf[10016]": "cf[10016]", "cf[10017]": "cf[10017]", "cf[10018]": `"Größe"`, "cf[10019]": "cf[10019]", "cf[10020]": "Plain",
	} {
		if !slices.ContainsFunc(names, func(n Name) bool { return n.Field == field && n.Text == want }) {
			t.Errorf("%s isn't written as %s", field, want)
		}
	}
	for _, name := range []string{"", "twice", "nothing", `"`, `"a" b`, "customfield_10001"} {
		if field, ok := c.Find(name); ok {
			t.Errorf("Find(%q) = %s", name, field)
		}
	}
}

func TestReferenceFunctions(t *testing.T) {
	uses := func(name string) []string {
		return []string{" = " + name + "()", " IN " + name + "()", " IN " + name + "(x)", " IN (" + name + "())", " = " + name + "(x)"}
	}
	for _, administrator := range []bool{true, false} {
		c := testCatalog(administrator)
		listed := map[string]bool{}
		for _, f := range c.Functions() {
			listed[f.Name] = true
			inPlace := false
			for i, use := range uses(f.Name) {
				_, err := c.Parse(string(f.Of) + use)
				if err == nil && (i == 1 || i == 2) {
					inPlace = true
				}
			}
			if inPlace != f.List {
				t.Errorf("%s takes the place of a list: %v", f.Name, inPlace)
			}
		}
		for _, name := range []string{"currentUser", "membersOf", "linkedIssues", "openSprints", "closedSprints", "futureSprints", "startOfDay", "startOfWeek", "startOfMonth", "startOfYear",
			"releasedVersions", "unreleasedVersions", "latestReleasedVersion", "earliestUnreleasedVersion", "now"} {
			accepted := false
			for _, n := range c.Names() {
				for _, use := range uses(name) {
					_, err := c.Parse(n.Text + use)
					accepted = accepted || err == nil
				}
			}
			if accepted != listed[name] {
				t.Errorf("%s: accepted is %v for administrator %v", name, accepted, administrator)
			}
		}
	}
}

func TestReservedWords(t *testing.T) {
	for _, word := range Reserved {
		if q, err := Parse("labels = " + word); err == nil && q.Where.Values[0].Kind == Literal {
			t.Errorf("%s needs no quotes", word)
		}
		if q, err := Parse("labels = " + Quote(word)); err != nil || q.Where.Values[0].Text != word {
			t.Errorf("%s in quotes: %v", word, err)
		}
	}
}
