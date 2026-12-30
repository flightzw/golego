package lite

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"time"
)

// DeclarationOption configures field declarations and query behavior.
type DeclarationOption func(*declarationConfig) error

// IdentOption configures a single field declaration.
type IdentOption func(*identConfig) error

// Limits bounds parser work and the number of generated SQL parameters.
type Limits struct {
	MaxInputBytes int
	MaxConditions int
	MaxInValues   int
	MaxValues     int
}

// Declarations contains immutable field and query rules and supports concurrent
// parsing. Construct it with NewDeclarations.
type Declarations struct {
	fields   map[string]fieldRule
	sortable map[string]struct{}
	limits   Limits
	timeRule timeRule
}

// NewDeclarations registers query fields and validates all backend configuration.
// Global options such as WithTimeLayout and WithSortableFields may appear before
// or after field declarations. Without field declarations, only an empty filter
// is accepted; without WithSortableFields, only an empty order is accepted.
func NewDeclarations(options ...DeclarationOption) (*Declarations, error) {
	c := declarationConfig{
		fields:   make(map[string]fieldRule),
		limits:   Limits{MaxInputBytes: 8 * 1024, MaxConditions: 32, MaxInValues: 100, MaxValues: 1000},
		timeRule: timeRule{layout: time.RFC3339, location: time.UTC},
	}
	for _, option := range options {
		if err := option(&c); err != nil {
			return nil, err
		}
	}
	return &Declarations{
		fields:   c.fields,
		sortable: c.sortable,
		limits:   c.limits,
		timeRule: c.timeRule,
	}, nil
}

type timeRule struct {
	layout   string
	location *time.Location
}

type fieldRule struct {
	typ           Type
	column        string
	hasOperator   Operator
	operators     Operator
	allowedValues map[any]struct{}
}

type declarationConfig struct {
	fields      map[string]fieldRule
	sortable    map[string]struct{}
	sortableSet bool
	limits      Limits
	timeRule    timeRule
	timeSet     bool
}

type identConfig struct {
	column        string
	columnSet     bool
	operators     Operator
	operatorsSet  bool
	allowedValues []any
	valuesSet     bool
}

// DeclareIdent registers a public query field and its type. Each field may be
// registered only once, even if repeated registrations specify the same type.
// All operations supported by the field type are enabled by default, with ':'
// using OpHas (substring containment). WithOperators may replace this with
// OpHasPrefix or OpHasSuffix and otherwise restrict the operation allowlist.
func DeclareIdent(field string, typ Type, options ...IdentOption) DeclarationOption {
	options = slices.Clone(options)
	return func(c *declarationConfig) error {
		if !validField(field) || typ < TypeString || typ > TypeDate {
			return fmt.Errorf("lite: invalid field declaration %q", field)
		}
		if _, exists := c.fields[field]; exists {
			return fmt.Errorf("lite: duplicate field declaration %q", field)
		}
		var config identConfig
		for _, option := range options {
			if err := option(&config); err != nil {
				return fmt.Errorf("lite: field %q: %w", field, err)
			}
		}
		var allowedValues map[any]struct{}
		supported := defaultOperators(typ)
		if config.valuesSet {
			if !enumType(typ) {
				return fmt.Errorf("lite: field %q does not support allowed values", field)
			}
			allowedValues = make(map[any]struct{}, len(config.allowedValues))
			for _, value := range config.allowedValues {
				if !valueMatchesType(typ, value) {
					return fmt.Errorf("lite: allowed value %T does not match declared type for field %q", value, field)
				}
				allowedValues[value] = struct{}{}
			}
			supported = OpDiscrete
		}
		operators := supported
		hasOperator := OpHas
		if config.operatorsSet {
			if hasOps := config.operators & opHasMask; hasOps != 0 {
				if supported&OpHas == 0 {
					return fmt.Errorf("lite: unsupported operator %q for field %q", hasOps, field)
				}
				if bits.OnesCount16(uint16(hasOps)) > 1 {
					return fmt.Errorf("lite: field %q accepts only one ':' operation", field)
				}
				hasOperator = hasOps
			}
			if unsupported := (config.operators &^ opHasMask) &^ supported; unsupported != 0 {
				return fmt.Errorf("lite: unsupported operator %q for field %q", unsupported, field)
			}
			operators = config.operators
		}
		c.fields[field] = fieldRule{
			typ:           typ,
			column:        config.column,
			hasOperator:   hasOperator,
			operators:     operators,
			allowedValues: allowedValues,
		}
		return nil
	}
}

// DeclareStringIdent registers a TypeString field with optional operation rules.
func DeclareStringIdent(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeString, options...)
}

// DeclareInt64Ident registers a TypeInt64 field with optional operation rules.
func DeclareInt64Ident(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeInt64, options...)
}

// DeclareUint64Ident registers a TypeUint64 field with optional operation rules.
func DeclareUint64Ident(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeUint64, options...)
}

// DeclareFloat64Ident registers a TypeFloat64 field with optional operation rules.
func DeclareFloat64Ident(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeFloat64, options...)
}

// DeclareBoolIdent registers a TypeBool field with optional operation rules.
func DeclareBoolIdent(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeBool, options...)
}

// DeclareDateTimeIdent registers a TypeDateTime field with optional operation rules.
func DeclareDateTimeIdent(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeDateTime, options...)
}

// DeclareDateIdent registers a TypeDate field with optional operation rules.
func DeclareDateIdent(field string, options ...IdentOption) DeclarationOption {
	return DeclareIdent(field, TypeDate, options...)
}

// WithLimits replaces all defaults. Every limit must be positive.
func WithLimits(limits Limits) DeclarationOption {
	return func(c *declarationConfig) error {
		if limits.MaxInputBytes <= 0 || limits.MaxConditions <= 0 || limits.MaxInValues <= 0 || limits.MaxValues <= 0 {
			return fmt.Errorf("lite: all limits must be positive")
		}
		c.limits = limits
		return nil
	}
}

// WithTimeLayout sets one layout and location for all TypeDateTime fields in a
// declaration set. It replaces the RFC3339/UTC default. ISO date literals use
// midnight in location. TypeDate keeps its independent date conversion rules.
func WithTimeLayout(layout string, location *time.Location) DeclarationOption {
	return func(c *declarationConfig) error {
		if layout == "" || location == nil {
			return fmt.Errorf("lite: time configuration requires a layout and location")
		}
		if c.timeSet {
			return fmt.Errorf("lite: time layout may only be configured once")
		}
		c.timeRule, c.timeSet = timeRule{layout: layout, location: location}, true
		return nil
	}
}

// WithSortableFields registers the global allowlist of fields permitted by
// Declarations.ParseOrderBy, Declarations.ParsePaginationOptions and
// Declarations.ParseListOptions. Sortable fields are independent of filter
// declarations and may be configured before or after DeclareIdent options.
// Duplicate field names are deduplicated; passing an empty list or calling
// WithSortableFields more than once is rejected.
func WithSortableFields(fields ...string) DeclarationOption {
	fields = slices.Clone(fields)
	return func(c *declarationConfig) error {
		if c.sortableSet {
			return fmt.Errorf("lite: sortable fields may only be configured once")
		}
		if len(fields) == 0 {
			return fmt.Errorf("lite: sortable fields must not be empty")
		}
		allowed := make(map[string]struct{}, len(fields))
		for _, field := range fields {
			if !validField(field) {
				return fmt.Errorf("lite: invalid sortable field %q", field)
			}
			allowed[field] = struct{}{}
		}
		c.sortable, c.sortableSet = allowed, true
		return nil
	}
}

// WithColumn maps a declared public field to a storage column path (such as
// "title" or "users.title"). Parse errors always report the public field name,
// while parsed Conditions and matching sortable OrderFields carry the mapped
// column path for dialect adapters. Configuring a column more than once or
// passing an invalid column path is rejected.
func WithColumn(column string) IdentOption {
	return func(c *identConfig) error {
		if c.columnSet {
			return fmt.Errorf("column may only be configured once")
		}
		if !validColumnPath(column) {
			return fmt.Errorf("invalid column path %q", column)
		}
		c.column, c.columnSet = column, true
		return nil
	}
}

// WithOperators explicitly replaces a field's default allowed operations with
// the given non-zero operator bitmask (e.g. OpEqual | OpNotEqual or OpRange).
// Passing 0 or multiple WithOperators options on one field is rejected. String
// fields may choose only one of OpHas, OpHasPrefix and OpHasSuffix for ':'.
func WithOperators(operators Operator) IdentOption {
	return func(c *identConfig) error {
		if c.operatorsSet {
			return fmt.Errorf("operators may only be configured once")
		}
		if operators == 0 {
			return fmt.Errorf("operators must not be empty")
		}
		c.operators, c.operatorsSet = operators, true
		return nil
	}
}

// WithValues restricts a field to a non-empty allowlist of discrete values.
// Only TypeString, TypeInt64 and TypeUint64 fields are supported, and every
// value must match the declared field type (string, int64 or uint64).
// Duplicate values are deduplicated; configuring allowed values more than once
// or passing an empty set is rejected.
//
// When allowed values are configured, the field's default allowed operations
// narrow to OpEqual, OpNotEqual and OpIn, and non-discrete operations (range,
// between and ':') are rejected.
func WithValues(values ...any) IdentOption {
	values = slices.Clone(values)
	return func(c *identConfig) error {
		if c.valuesSet {
			return fmt.Errorf("allowed values may only be configured once")
		}
		if len(values) == 0 {
			return fmt.Errorf("allowed values must not be empty")
		}
		c.allowedValues, c.valuesSet = values, true
		return nil
	}
}

// WithStringValues restricts a TypeString field to a non-empty allowlist of
// string or string-based enum values.
func WithStringValues[T ~string](values ...T) IdentOption {
	raw := make([]any, len(values))
	for i, value := range values {
		raw[i] = string(value)
	}
	return WithValues(raw...)
}

// WithIntValues restricts a TypeInt64 field to a non-empty allowlist of signed
// integer or integer-based enum values (such as protobuf int32 enums).
func WithIntValues[T ~int | ~int8 | ~int16 | ~int32 | ~int64](values ...T) IdentOption {
	raw := make([]any, len(values))
	for i, value := range values {
		raw[i] = int64(value)
	}
	return WithValues(raw...)
}

// WithUintValues restricts a TypeUint64 field to a non-empty allowlist of
// unsigned integer or unsigned-integer-based enum values.
func WithUintValues[T ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64](values ...T) IdentOption {
	raw := make([]any, len(values))
	for i, value := range values {
		raw[i] = uint64(value)
	}
	return WithValues(raw...)
}

func defaultOperators(typ Type) Operator {
	operators := OpDiscrete
	if typ == TypeString {
		operators |= OpHas
	}
	if rangeType(typ) {
		operators |= OpRange
	}
	return operators
}

func enumType(typ Type) bool {
	return typ == TypeString || typ == TypeInt64 || typ == TypeUint64
}

func valueMatchesType(typ Type, value any) bool {
	switch typ {
	case TypeString:
		_, ok := value.(string)
		return ok
	case TypeInt64:
		_, ok := value.(int64)
		return ok
	case TypeUint64:
		_, ok := value.(uint64)
		return ok
	default:
		return false
	}
}

func validColumnPath(path string) bool {
	for _, part := range strings.Split(path, ".") {
		if part == "" || !letter(part[0]) {
			return false
		}
		for i := 1; i < len(part); i++ {
			if !letter(part[i]) && !digit(part[i]) {
				return false
			}
		}
	}
	return true
}

func validField(field string) bool {
	for _, part := range strings.Split(field, ".") {
		if part == "" || reserved(part) || !letter(part[0]) {
			return false
		}
		for i := 1; i < len(part); i++ {
			if !letter(part[i]) && !digit(part[i]) {
				return false
			}
		}
	}
	return true
}

func reserved(word string) bool {
	switch word {
	case "AND", "OR", "NOT", "IN", "BETWEEN", "in", "between", "true", "false", "null", "NULL":
		return true
	default:
		return false
	}
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func digit(c byte) bool  { return c >= '0' && c <= '9' }
