// Package lite parses an AND-only, typed subset of AIP-style list filters.
package lite

import "slices"

// Type is the declared storage-independent type of a public field.
type Type uint8

const (
	TypeString Type = iota + 1
	TypeInt64
	TypeUint64
	TypeFloat64
	TypeBool
	TypeDateTime // Date/time instant; also accepts ISO date literals.
	TypeDate     // Calendar date without time of day or timezone.
)

// Operator identifies a query operation. OpBetween is used for registration;
// parsed between calls are expanded to OpGreaterEqual and OpLessEqual.
// OpHasPrefix and OpHasSuffix are backend variants of the ':' syntax, chosen
// during field registration and preserved in parsed conditions.
type Operator string

const (
	OpEqual        Operator = "="
	OpNotEqual     Operator = "!="
	OpLess         Operator = "<"
	OpLessEqual    Operator = "<="
	OpGreater      Operator = ">"
	OpGreaterEqual Operator = ">="
	OpHas          Operator = ":"
	OpHasPrefix    Operator = ":prefix"
	OpHasSuffix    Operator = ":suffix"
	OpIn           Operator = "in"
	OpBetween      Operator = "between"
)

// Condition is a snapshot of a parsed condition. Values contain only string,
// int64, uint64, float64, bool, Date or UTC time.Time, according to Type.
type Condition struct {
	Field    string
	Type     Type
	Operator Operator
	Values   []any
}

// Filter contains immutable AND conditions. Its zero value adds no predicate.
type Filter struct{ conditions []Condition }

// Conditions returns independent copies, including each values slice.
func (f Filter) Conditions() []Condition {
	result := slices.Clone(f.conditions)
	for i := range result {
		result[i].Values = slices.Clone(result[i].Values)
	}
	return result
}
