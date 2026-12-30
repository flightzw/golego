// Package lite parses an AND-only, typed subset of AIP-style list filters.
package lite

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

const (
	TypeString Type = iota + 1
	TypeInt64
	TypeUint64
	TypeFloat64
	TypeBool
	TypeDateTime // Date/time instant; also accepts ISO date literals.
	TypeDate     // Calendar date without time of day or timezone.
)

const (
	OpEqual Operator = 1 << iota
	OpNotEqual
	OpLess
	OpLessEqual
	OpGreater
	OpGreaterEqual
	OpHas
	OpHasPrefix
	OpHasSuffix
	OpIn
	OpBetween

	OpDiscrete = OpEqual | OpNotEqual | OpIn
	OpCompare  = OpLess | OpLessEqual | OpGreater | OpGreaterEqual
	OpRange    = OpCompare | OpBetween

	opHasMask = OpHas | OpHasPrefix | OpHasSuffix
	opAllMask = OpDiscrete | OpRange | opHasMask
)

var _ fmt.Stringer = Operator(0)

var operatorNames = []struct {
	op   Operator
	name string
}{
	{OpEqual, "="},
	{OpNotEqual, "!="},
	{OpLess, "<"},
	{OpLessEqual, "<="},
	{OpGreater, ">"},
	{OpGreaterEqual, ">="},
	{OpHas, ":"},
	{OpHasPrefix, ":prefix"},
	{OpHasSuffix, ":suffix"},
	{OpIn, "in"},
	{OpBetween, "between"},
}

// Type is the declared storage-independent type of a public field.
type Type uint8

// Operator is a bitmask identifying one or more query operations.
// Single-bit values are stored in parsed Conditions; bitwise OR combinations
// and presets (OpDiscrete, OpCompare, OpRange) may be passed to WithOperators.
//
// OpBetween is used for registration; parsed between calls are expanded to
// OpGreaterEqual and OpLessEqual. OpHasPrefix and OpHasSuffix are backend
// variants of the ':' syntax, chosen during field registration and preserved
// in parsed conditions.
type Operator uint16

// String returns the canonical token or pipe-joined names for the operator mask.
func (o Operator) String() string {
	if o == 0 {
		return ""
	}
	names := make([]string, 0, bits.OnesCount16(uint16(o)))
	for _, entry := range operatorNames {
		if o&entry.op != 0 {
			names = append(names, entry.name)
		}
	}
	if unknown := o &^ opAllMask; unknown != 0 {
		names = append(names, fmt.Sprintf("Operator(0x%x)", uint16(unknown)))
	}
	return strings.Join(names, "|")
}

// Condition is a snapshot of a parsed condition. Field holds the declared
// public name; Column holds the optional mapped storage column path configured
// via WithColumn (empty when unmapped). Values contain only string, int64,
// uint64, float64, bool, Date or UTC time.Time, according to Type.
type Condition struct {
	Field    string
	Column   string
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
