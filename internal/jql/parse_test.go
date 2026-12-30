package jql

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCanonical(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  \n", ""},
		{"order By issueKey desc, DUE, statuscategory asc", "ORDER BY key DESC, duedate ASC, statusCategory ASC"},
		{"Project=DEMO and IssueType!=Bug", `project = "DEMO" AND type != "Bug"`},
		{"id>=12 || issue < DEMO-3 && !status=Done", `key >= 12 OR key < "DEMO-3" AND NOT status = "Done"`},
		{"!(key=1 or key=2) AND (key=3 OR key=4)", "NOT (key = 1 OR key = 2) AND (key = 3 OR key = 4)"},
		{"key=1 AND (key=2 AND key=3)", "key = 1 AND (key = 2 AND key = 3)"},
		{"((priority>Low)) order by updated DESC", `priority > "Low" ORDER BY updated DESC`},
		{"assignee = CURRENTuser ( ) or reporter in (currentuser(), 'Mei Tanaka')", `assignee = currentUser() OR reporter IN (currentUser(), "Mei Tanaka")`},
		{`"StatusCategory" = 'In Progress' AND due is NULL`, `statusCategory = "In Progress" AND duedate IS EMPTY`},
		{"resolution Is nOt null AND labels != empty", "resolution IS NOT EMPTY AND labels != EMPTY"},
		{`labels not IN ('EMPTY',"NULL",123,"123",a-b)`, `labels NOT IN ("EMPTY", "NULL", 123, "123", "a-b")`},
		{`summary ~ 'it\'s "blue" \\ 😀' and description !~ "a\"b"`, `summary ~ "it's \"blue\" \\ 😀" AND description !~ "a\"b"`},
		{`text~"AND" or description is empty`, `text ~ "AND" OR description IS EMPTY`},
		{`created >= "2026/12/31 23:59" AND updated <= '2024-02-29'`, `created >= "2026/12/31 23:59" AND updated <= "2024-02-29"`},
		{`reporter not in MEMBERSof ('A "team"')`, `reporter NOT IN membersOf("A \"team\"")`},
		{`issue in linkedissues(demo-1) or id NOT in linkedIssues('DEMO-2' , 'is "really" blocked by')`, `key IN linkedIssues("demo-1") OR key NOT IN linkedIssues("DEMO-2", "is \"really\" blocked by")`},
		{"Sprint in OPENsprints() and sprint not in (futureSprints ( ), 'openSprints()', 5)", `sprint IN (openSprints()) AND sprint NOT IN (futureSprints(), "openSprints()", 5)`},
		{"sprint = 'Week 1' OR sprint is empty ORDER BY sprint", `sprint = "Week 1" OR sprint IS EMPTY ORDER BY sprint ASC`},
		{"fixversion in RELEASEDversions ( ) or AffectedVersion not in unreleasedVersions('My shop')", `fixVersion IN (releasedVersions()) OR affectedVersion NOT IN (unreleasedVersions("My shop"))`},
		{"fixVersion != latestReleasedVersion(12) AND affectedVersion in (2.0, 'releasedVersions()', earliestUnreleasedVersion(DEMO))", `fixVersion != latestReleasedVersion("12") AND affectedVersion IN (2.0, "releasedVersions()", earliestUnreleasedVersion("DEMO"))`},
		{`due IN (-7d, '2w', -4h, 30m, 2026/12/31)`, `duedate IN (-7d, 2w, -4h, 30m, "2026/12/31")`},
		{`created >= STARTofday() and updated <= startOfYear()`, `created >= startOfDay() AND updated <= startOfYear()`},
		{`due < startOfMonth()`, `duedate < startOfMonth()`},
	} {
		t.Run(tc.input, func(t *testing.T) {
			q, err := Parse(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := q.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			checkRoundTrip(t, q)
		})
	}
}

func TestTree(t *testing.T) {
	q, err := Parse("summary ~ 'אב😀' OR !id=42 &&\n due >= -7d ORDER BY issue desc")
	if err != nil {
		t.Fatal(err)
	}
	e := q.Where
	if e.Op != Or || e.Pos != (Position{1, 17}) || e.Left.Op != Match || e.Right.Op != And || e.Right.Left.Op != Not {
		t.Fatalf("unexpected precedence or position in %+v", e)
	}
	key := e.Right.Left.Right
	if key.Field != "key" || key.Op != Equal || key.Values[0] != (Value{Position{1, 24}, Number, "42", ""}) {
		t.Fatalf("unexpected key comparison %+v", key)
	}
	due := e.Right.Right
	if due.Field != "duedate" || due.Pos != (Position{2, 2}) || due.OpPos != (Position{2, 6}) || due.Values[0] != (Value{Position{2, 9}, RelativeDate, "-7d", ""}) {
		t.Fatalf("unexpected date comparison %+v", due)
	}
	if len(q.OrderBy) != 1 || q.OrderBy[0] != (Sort{Position{2, 22}, "key", true}) {
		t.Fatalf("unexpected sort %+v", q.OrderBy)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		input     string
		line, col int
		message   string
	}{
		{"summary ~ 'אב😀'\n AND status = ", 2, 15, "expected a value"},
		{"text ~ 'é😀' AND unknown = x", 1, 17, "unknown field"},
		{"summary ~ 'abc", 1, 11, "closing"},
		{"text ~ \"x\\", 1, 11, "backslash"},
		{"key = \xff", 1, 7, "UTF-8"},
		{"()", 1, 2, "field name"},
		{"(key=1", 1, 7, "expected )"},
		{"id=1 OR", 1, 8, "field name"},
		{"labels = ???", 1, 10, "expected a value"},
		{"startOfDay()", 1, 1, "function startOfDay()"},
		{"key = AND", 1, 7, "expected a value"},
		{"project=DEMO status=Done", 1, 14, "expected AND"},
		{"type NOT Bug", 1, 10, "expected IN"},
		{"labels in a", 1, 11, "expected ("},
		{"labels in ()", 1, 12, "expected a value"},
		{"key in (1,)", 1, 11, "expected a value"},
		{"key in (1 2)", 1, 11, "comma"},
		{"due is not 'NULL'", 1, 12, "EMPTY or NULL"},
		{"status was Done", 1, 8, "WAS is not supported yet"},
		{"assignee changed", 1, 10, "CHANGED is not supported yet"},
		{"CF[12] = 1", 1, 1, "unknown field"},
		{"created > startOfWeek(-1)", 1, 23, "takes no arguments"},
		{"status = startOfDay()", 1, 10, "use startOfDay() with"},
		{"created in (startOfMonth())", 1, 13, "use startOfMonth() with"},
		{"status in membersOf('team')", 1, 11, "membersOf()"},
		{"assignee = membersOf(team)", 1, 12, "IN or NOT IN"},
		{"reporter in membersOf()", 1, 23, "group name"},
		{"watcher in membersOf(a,b)", 1, 23, "expected )"},
		{"assignee in linkedIssues(DEMO-1)", 1, 13, "with issue"},
		{"key = linkedIssues(DEMO-1)", 1, 7, "IN or NOT IN"},
		{"key in linkedIssues()", 1, 21, "key of an issue"},
		{"key in linkedIssues(DEMO-1,)", 1, 28, "description"},
		{"key in linkedIssues(DEMO-1, blocks, causes)", 1, 35, "expected )"},
		{"assignee=currentUser(1)", 1, 22, "no arguments"},
		{"status=currentUser()", 1, 8, "assignee or reporter"},
		{"sprint = openSprints()", 1, 10, "IN or NOT IN"},
		{"sprint in openSprints", 1, 11, "expected ("},
		{"sprint in openSprints(1)", 1, 23, "no arguments"},
		{"status in openSprints()", 1, 11, "in place of a list"},
		{"fixVersion = releasedVersions()", 1, 14, "IN or NOT IN"},
		{"fixVersion = latestReleasedVersion()", 1, 36, "expected a project"},
		{"fixVersion in latestReleasedVersion(DEMO)", 1, 15, "in place of a list"},
		{"fixVersion in releasedVersions(DEMO, SHOP)", 1, 36, "expected )"},
		{"fixVersion is releasedVersions()", 1, 15, "releasedVersions()"},
		{"component in releasedVersions()", 1, 14, "in place of a list"},
		{"fixVersion > 1", 1, 12, "expected an operator"},
		{"ORDER BY fixVersion", 1, 10, "cannot sort"},
		{"due = 2025-02-29", 1, 7, "expected a date"},
		{`updated < "2026/01/01 24:00"`, 1, 11, "expected a date"},
		{"created > -2y", 1, 11, "expected a date"},
		{"ORDER status", 1, 7, "expected BY"},
		{"order by key,", 1, 14, "field name"},
		{"order by key up", 1, 14, "expected ASC"},
		{"order by text", 1, 10, "single field"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			_, err := Parse(tc.input)
			e, ok := err.(*Error)
			if !ok || e.Pos != (Position{tc.line, tc.col}) || !strings.Contains(e.Message, tc.message) {
				t.Fatalf("got %v, want %q at %d,%d", err, tc.message, tc.line, tc.col)
			}
		})
	}
}

func TestFieldOperators(t *testing.T) {
	for _, input := range []string{
		"summary = x", "description in (x)", "text is empty", "project > 1", "key ~ x",
		"type < Bug", "status ~ x", "statusCategory >= Done", "priority !~ Low",
		"resolution < Fixed", "assignee > 2", "reporter ~ x", "labels <= 1",
		"created ~ x", "updated !~ x", "due ~ x", "key = NULL", "labels in (EMPTY)",
	} {
		if _, err := Parse(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestLimits(t *testing.T) {
	for _, tc := range []struct{ valid, invalid, limit string }{
		{"text~" + strings.Repeat("😀", 9995), "text~" + strings.Repeat("😀", 9996), "10000"},
		{strings.Repeat("(", 50) + "id=1" + strings.Repeat(")", 50), strings.Repeat("(", 50) + "!id=1" + strings.Repeat(")", 50), "50"},
		{strings.Repeat("!", 50) + "id=1", strings.Repeat("!", 51) + "id=1", "50"},
		{"id in (" + strings.Repeat("1,", 999) + "1)", "id in (" + strings.Repeat("1,", 1000) + "1)", "1000"},
	} {
		if _, err := Parse(tc.valid); err != nil {
			t.Error(err)
		}
		if _, err := Parse(tc.invalid); err == nil || !strings.Contains(err.Error(), tc.limit) {
			t.Errorf("expected limit %s, got %v", tc.limit, err)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "(", "!", "\xff", "text ~ '🚲\\", "assignee IN (currentUser(), 'NULL')", "!(id=1 || due < -2d) ORDER BY created", "labels not in (a,)", strings.Repeat("!", 10000)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		q, err := Parse(input)
		if err == nil {
			checkRoundTrip(t, q)
		}
	})
}

func checkRoundTrip(t *testing.T, q *Query) {
	t.Helper()
	s := q.String()
	// Adding spaces and quotes can take a query past the input limit.
	if utf8.RuneCountInString(s) > maxLength {
		return
	}
	again, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, tree := range []*Query{q, again} {
		clearPositions(tree.Where)
		for i := range tree.OrderBy {
			tree.OrderBy[i].Pos = Position{}
		}
	}
	if !reflect.DeepEqual(q, again) || again.String() != s {
		t.Fatalf("tree changed after printing %q", s)
	}
}

func clearPositions(e *Expr) {
	if e == nil {
		return
	}
	e.Pos, e.OpPos = Position{}, Position{}
	for i := range e.Values {
		e.Values[i].Pos = Position{}
	}
	clearPositions(e.Left)
	clearPositions(e.Right)
}
