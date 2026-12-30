package jql

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/worktime"
)

const (
	maxDepth  = 50
	maxValues = 1000
)

type Catalog struct {
	canSeeMembers bool
	byName        map[string][]string
	custom        map[Field]fields.Field
}

func NewCatalog(all []fields.Field, administrator bool) Catalog {
	c := Catalog{access.Administer.Allows(administrator, nil), map[string][]string{}, map[Field]fields.Field{}}
	for _, f := range all {
		id := "cf[" + strconv.FormatInt(f.ID, 10) + "]"
		name := strings.ToLower(f.Name)
		c.byName[name] = append(c.byName[name], id)
		c.custom[Field(id)] = f
	}
	return c
}

type parser struct {
	Catalog
	tokens []token
}

func (p *parser) peek() token { return p.tokens[0] }

func (p *parser) take() token {
	t := p.peek()
	if t.kind != end {
		p.tokens = p.tokens[1:]
	}
	return t
}

func (p *parser) accept(s string) bool {
	if !p.peek().is(s) {
		return false
	}
	p.take()
	return true
}

// Parse returns a positioned *Error for an invalid query.
func Parse(input string) (*Query, error) {
	return Catalog{canSeeMembers: true}.Parse(input)
}

func (c Catalog) Parse(input string) (*Query, error) {
	tokens, err := lex(input)
	if err != nil {
		return nil, err
	}
	p := parser{c, tokens}
	q := &Query{Custom: c.custom}
	if p.peek().kind != end && !p.peek().is("ORDER") {
		q.Where, err = p.expr(0, 1)
		if err != nil {
			return nil, err
		}
	}
	if p.accept("ORDER") {
		if !p.accept("BY") {
			return nil, p.peek().pos.errorf("expected BY after ORDER")
		}
		for {
			pos := p.peek().pos
			field, err := p.field()
			if err != nil {
				return nil, err
			}
			if field == "text" {
				return nil, pos.errorf("expected a single field to sort by, such as summary")
			}
			if !c.Orderable(field) {
				return nil, pos.errorf("cannot sort by %s, choose a single value other than long text", field)
			}
			desc := p.accept("DESC")
			if !desc {
				p.accept("ASC")
			}
			q.OrderBy = append(q.OrderBy, Sort{pos, field, desc})
			if !p.accept(",") {
				break
			}
		}
		if p.peek().kind != end {
			return nil, p.peek().pos.errorf("expected ASC, DESC, a comma or the end of the query")
		}
	}
	if p.peek().kind != end {
		return nil, p.peek().pos.errorf("expected AND, OR, ORDER BY or the end of the query")
	}
	return q, nil
}

func precedence(op Operator) int {
	switch op {
	case Or:
		return 1
	case And:
		return 2
	case Not:
		return 3
	}
	return 4
}

func (p *parser) expr(depth, min int) (*Expr, error) {
	left, err := p.term(depth)
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		var op Operator
		switch {
		case t.is("AND"), t.is("&&"):
			op = And
		case t.is("OR"), t.is("||"):
			op = Or
		default:
			return left, nil
		}
		if precedence(op) < min {
			return left, nil
		}
		p.take()
		right, err := p.expr(depth, precedence(op)+1)
		if err != nil {
			return nil, err
		}
		left = &Expr{Pos: t.pos, OpPos: t.pos, Op: op, Left: left, Right: right}
	}
}

func (p *parser) term(depth int) (*Expr, error) {
	t := p.peek()
	if t.is("(") || t.is("NOT") || t.is("!") {
		if depth == maxDepth {
			return nil, t.pos.errorf("use at most %d levels of parentheses and NOT", maxDepth)
		}
		if p.accept("(") {
			e, err := p.expr(depth+1, 1)
			if err != nil {
				return nil, err
			}
			if !p.accept(")") {
				return nil, p.peek().pos.errorf("expected )")
			}
			return e, nil
		}
		p.take()
		e, err := p.term(depth + 1)
		if err != nil {
			return nil, err
		}
		return &Expr{Pos: t.pos, OpPos: t.pos, Op: Not, Right: e}, nil
	}
	return p.comparison()
}

func (p *parser) comparison() (*Expr, error) {
	pos := p.peek().pos
	field, err := p.field()
	if err != nil {
		return nil, err
	}
	e := &Expr{Pos: pos, Field: field, OpPos: p.peek().pos}
	e.Op, err = p.operator(field)
	if err != nil {
		return nil, err
	}
	list := e.Op == In || e.Op == NotIn
	if list && p.peek().is("membersOf") && p.tokens[1].is("(") {
		t := p.take()
		p.take()
		if !p.person(field) {
			return nil, t.pos.errorf("use membersOf() with voter, watcher, assignee, reporter or a custom people field")
		}
		if !p.canSeeMembers {
			return nil, t.pos.errorf("only server administrators can use membersOf()")
		}
		name := p.take()
		if !name.literal() || strings.ContainsRune(name.text, 0) || name.text == "" {
			return nil, name.pos.errorf("expected a group name")
		}
		if !p.accept(")") {
			return nil, p.peek().pos.errorf("expected ) after the group name")
		}
		e.Values = []Value{{Pos: t.pos, Kind: MembersOf, Text: name.text}}
		return e, nil
	}
	if list && p.peek().is("linkedIssues") && p.tokens[1].is("(") {
		e.Values, err = p.linkedIssues(field)
		return e, err
	}
	// A function can take the place of a list.
	_, versions := versionFunction(p.peek().text)
	bare := list && p.peek().kind == word && p.tokens[1].is("(") &&
		(field == "sprint" && sprintFunction(p.peek().text) != "" || isVersion(field) && versions)
	if list && !bare && !p.accept("(") {
		t := p.take()
		if t.kind == word && p.peek().is("(") {
			return nil, t.pos.errorf("function %s() is not supported in place of a list", t.text)
		}
		return nil, t.pos.errorf("expected ( before the list of values")
	}
	for {
		if len(e.Values) == maxValues {
			return nil, p.peek().pos.errorf("a list can have at most %d values", maxValues)
		}
		v, err := p.value(field, e.Op)
		if err != nil {
			return nil, err
		}
		e.Values = append(e.Values, v)
		if !list || bare || !p.accept(",") {
			break
		}
	}
	if list && !bare && !p.accept(")") {
		return nil, p.peek().pos.errorf("expected a comma or ) after the value")
	}
	return e, nil
}

// linkedIssues reads the function with the key of an issue and, if it is there,
// the description of a kind of link.
func (p *parser) linkedIssues(field Field) ([]Value, error) {
	t := p.take()
	p.take()
	if field != "key" {
		return nil, t.pos.errorf("use linkedIssues() with issue")
	}
	key := p.take()
	if !key.literal() || strings.ContainsRune(key.text, 0) || key.text == "" {
		return nil, key.pos.errorf("expected the key of an issue")
	}
	values := []Value{{Pos: key.pos, Kind: LinkedIssues, Text: key.text}}
	if p.accept(",") {
		description := p.take()
		if !description.literal() || strings.ContainsRune(description.text, 0) || description.text == "" {
			return nil, description.pos.errorf("expected the description of a link, such as \"blocks\"")
		}
		values = append(values, Value{Pos: description.pos, Text: description.text})
	}
	if !p.accept(")") {
		return nil, p.peek().pos.errorf("expected ) after the values of linkedIssues")
	}
	return values, nil
}

func (p *parser) field() (Field, error) {
	t := p.take()
	if t.kind != word && t.kind != quoted {
		return "", t.pos.errorf("expected a field name")
	}
	if t.kind == word && p.peek().is("(") {
		return "", t.pos.errorf("function %s() is not supported as a field", t.text)
	}
	switch found := p.lookup(t.text); len(found) {
	case 0:
		return "", t.pos.errorf("unknown field %q", t.text)
	case 1:
		return found[0], nil
	default:
		return "", t.pos.errorf("ambiguous field %q, choose from %s", t.text, strings.Join(p.byName[strings.ToLower(t.text)], ", "))
	}
}

func (p *parser) operator(field Field) (Operator, error) {
	t := p.take()
	op := Operator(strings.ToUpper(t.text))
	switch op {
	case "WAS", "CHANGED":
		return "", t.pos.errorf("%s is not supported yet", op)
	case Not:
		if !p.accept("IN") {
			return "", p.peek().pos.errorf("expected IN after NOT")
		}
		op = NotIn
	case Is:
		if p.accept("NOT") {
			op = IsNot
		}
	}
	allowed := p.Operators(field)
	if t.kind == quoted || !slices.Contains(allowed, op) {
		var names []string
		for _, name := range allowed {
			names = append(names, string(name))
		}
		return "", t.pos.errorf("expected an operator for %s (choose from %s)", field, strings.Join(names, ", "))
	}
	return op, nil
}

var (
	decimal  = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]{1,3})?$`)
	number   = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)
	relative = regexp.MustCompile(`^[+-]?[0-9]+[wdhm]$`)
)

func (t token) literal() bool {
	if t.kind == quoted {
		return true
	}
	return t.kind == word && !slices.Contains(syntax, strings.ToUpper(t.text)) && !strings.ContainsAny(t.text, ";[]{}?*%#$^\x00")
}

// sprintFunction returns the function's usual spelling, or nothing for another name.
func sprintFunction(name string) string {
	for _, f := range sprintFunctions {
		if strings.EqualFold(f, name) {
			return f
		}
	}
	return ""
}

// dateFunction returns the function's usual spelling, or nothing for another name.
func dateFunction(name string) string {
	for _, f := range startFunctions {
		if strings.EqualFold(f, name) {
			return f
		}
	}
	return ""
}

func isDateField(field Field, kind string) bool {
	return kind == "datepicker" || kind == "datetime" || field == "created" || field == "updated" || field == "worklogDate" || field == "duedate"
}

// versionFunction is the same for functions with versions. list says that the function
// stands for a list, and then can do without a project.
func versionFunction(name string) (spelling string, list bool) {
	for _, f := range versionFunctions {
		if strings.EqualFold(f.name, name) {
			return f.name, f.list
		}
	}
	return "", false
}

// versions reads what follows the name of the function and its parenthesis.
func (p *parser) versions(t token, op Operator) (Value, error) {
	name, list := versionFunction(t.text)
	v := Value{Pos: t.pos, Kind: Versions, Text: name}
	if list && op != In && op != NotIn {
		return v, t.pos.errorf("use %s() with IN or NOT IN", name)
	}
	if list && p.accept(")") {
		return v, nil
	}
	project := p.take()
	if !project.literal() || project.text == "" || strings.ContainsRune(project.text, 0) {
		return v, project.pos.errorf("expected a project for %s", name)
	}
	v.Project = project.text
	if !p.accept(")") {
		return v, p.peek().pos.errorf("expected ) after the project")
	}
	return v, nil
}

// startOf reads startOfDay() and its siblings, which stand for a date.
func (p *parser) startOf(field Field, op Operator, t token) (Value, error) {
	name := dateFunction(t.text)
	v := Value{Pos: t.pos, Text: name + "()"}
	if !p.accept(")") {
		return v, p.peek().pos.errorf("%s() takes no arguments yet", name)
	}
	if !isDateField(field, p.custom[field].Kind) {
		return v, t.pos.errorf("use %s() with created, updated, duedate, worklogDate or a date field", name)
	}
	switch op {
	case Equal, NotEqual, Less, LessEqual, Greater, GreaterEqual:
		v.Kind = StartOf
		return v, nil
	}
	return v, t.pos.errorf("use %s() with =, !=, <, <=, > or >=", name)
}

func (p *parser) value(field Field, op Operator) (Value, error) {
	t := p.take()
	kind := p.custom[field].Kind
	v := Value{Pos: t.pos, Text: t.text}
	function, _ := versionFunction(t.text)
	switch {
	case t.kind == word && field == "sprint" && sprintFunction(t.text) != "" && p.accept("("):
		if !p.accept(")") {
			return v, p.peek().pos.errorf("expected ) because %s takes no arguments", t.text)
		}
		if op != In && op != NotIn {
			return v, t.pos.errorf("use %s() with IN or NOT IN", t.text)
		}
		v.Kind, v.Text = Sprints, sprintFunction(t.text)+"()"
	case t.kind == word && isVersion(field) && op != Is && op != IsNot && function != "" && p.accept("("):
		return p.versions(t, op)
	case t.kind == word && p.accept("("):
		if t.is("membersOf") || t.is("linkedIssues") {
			return v, t.pos.errorf("use %s() in place of the list after IN or NOT IN", t.text)
		}
		if dateFunction(t.text) != "" {
			return p.startOf(field, op, t)
		}
		if !t.is("currentUser") {
			return v, t.pos.errorf("function %s() is not supported yet", t.text)
		}
		if !p.accept(")") {
			return v, p.peek().pos.errorf("expected ) because currentUser takes no arguments")
		}
		if !p.person(field) || op == Is || op == IsNot {
			return v, t.pos.errorf("use currentUser() with =, !=, IN or NOT IN on voter, watcher, assignee or reporter, or a custom people field")
		}
		v.Kind, v.Text = CurrentUser, "currentUser()"
	case t.is("EMPTY") || t.is("NULL"):
		equality := op == Equal || op == NotEqual
		if op != Is && op != IsNot && !(equality && slices.Contains(p.Operators(field), Is)) {
			return v, t.pos.errorf("expected a nonempty value for %s %s", field, op)
		}
		v.Kind, v.Text = Empty, "EMPTY"
	case op == Is || op == IsNot:
		return v, t.pos.errorf("expected EMPTY or NULL after %s", op)
	case !t.literal() || strings.ContainsRune(t.text, 0):
		return v, t.pos.errorf("expected a value for %s", field)
	case field == "originalEstimate" || field == "remainingEstimate" || field == "timeSpent":
		if _, ok := worktime.Parse(t.text); !ok {
			return v, t.pos.errorf("expected a duration")
		}
	case kind == "float" || field == "votes":
		if !decimal.MatchString(t.text) {
			return v, t.pos.errorf("expected a decimal number")
		}
		v.Kind = Number
	case isDateField(field, kind):
		if relative.MatchString(t.text) {
			v.Kind = RelativeDate
			break
		}
		layout := "2006-01-02"
		if strings.Contains(t.text, "/") {
			layout = "2006/01/02"
		}
		if strings.Contains(t.text, " ") {
			layout += " 15:04"
		}
		if date, err := time.Parse(layout, t.text); err != nil || date.Format(layout) != t.text {
			return v, t.pos.errorf(`expected a date such as "2026-12-31", "2026/12/31 14:30" or -7d`)
		}
		v.Kind = Date
	case t.kind == word && number.MatchString(t.text):
		v.Kind = Number
	}
	return v, nil
}
