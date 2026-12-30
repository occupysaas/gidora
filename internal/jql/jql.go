// Package jql parses and prints the subset of JQL supported by Gidora.
package jql

import (
	"fmt"

	"github.com/occupysaas/gidora/internal/fields"
)

// Position counts lines and Unicode characters from one.
type Position struct {
	Line, Column int
}

type Error struct {
	Pos     Position
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Pos.Line, e.Pos.Column, e.Message)
}

func (pos Position) errorf(format string, args ...any) error {
	return &Error{pos, fmt.Sprintf(format, args...)}
}

type Query struct {
	Custom  map[Field]fields.Field
	Where   *Expr // nil matches all visible issues
	OrderBy []Sort
}

type Sort struct {
	Pos   Position
	Field Field
	Desc  bool
}

// Expr is a comparison (Field and Values), AND or OR (Left and Right),
// or NOT (Right only). Pos points to the field or logical operator.
type Expr struct {
	Pos         Position
	Op          Operator
	OpPos       Position
	Left, Right *Expr
	Field       Field
	Values      []Value
}

type Field string
type Operator string

const (
	And          Operator = "AND"
	Or           Operator = "OR"
	Not          Operator = "NOT"
	Equal        Operator = "="
	NotEqual     Operator = "!="
	Match        Operator = "~"
	NotMatch     Operator = "!~"
	Less         Operator = "<"
	LessEqual    Operator = "<="
	Greater      Operator = ">"
	GreaterEqual Operator = ">="
	In           Operator = "IN"
	NotIn        Operator = "NOT IN"
	Is           Operator = "IS"
	IsNot        Operator = "IS NOT"
)

type Value struct {
	Pos  Position
	Kind ValueKind
	Text string
	// Project is the argument of a function with versions, or empty for all projects.
	Project string
}

type ValueKind int

const (
	Literal ValueKind = iota
	Number
	Date
	RelativeDate
	Empty
	CurrentUser
	MembersOf // Text is the group name.
	Sprints   // openSprints(), closedSprints() or futureSprints()
	StartOf   // startOfDay(), startOfWeek(), startOfMonth() or startOfYear()
	// Text is the key of an issue. The description of a kind of link can follow as
	// a second value.
	LinkedIssues
	Versions // Text is the name of the function.
)
