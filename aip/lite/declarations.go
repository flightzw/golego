package lite

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Limits bounds parser work and the number of generated SQL parameters.
type Limits struct {
	MaxInputBytes int
	MaxConditions int
	MaxInValues   int
	MaxValues     int
}

type timeRule struct {
	layout   string
	location *time.Location
}

type fieldRule struct {
	typ           Type
	hasOperator   Operator
	operators     map[Operator]bool
	allowedValues map[any]struct{}
}

type declarationConfig struct {
	fields   map[string]fieldRule
	limits   Limits
	timeRule timeRule
	timeSet  bool
}

// DeclarationOption configures field declarations and query behavior.
type DeclarationOption func(*declarationConfig) error

// IdentOption configures a single field declaration.
type IdentOption func(*identConfig) error

type identConfig struct {
	operators     []Operator
	operatorsSet  bool
	allowedValues []any
	valuesSet     bool
}

// WithOperators explicitly replaces a field's default allowed operations.
// No arguments disables every operation. Duplicate operations are deduplicated;
// multiple WithOperators options on one field are rejected. String fields may
// choose only one of OpHas, OpHasPrefix and OpHasSuffix for the ':' syntax.
func WithOperators(operators ...Operator) IdentOption {
	operators = slices.Clone(operators)
	return func(c *identConfig) error {
		if c.operatorsSet {
			return fmt.Errorf("operators may only be configured once")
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
			if option == nil {
				return fmt.Errorf("lite: nil option for field %q", field)
			}
			if err := option(&config); err != nil {
				return fmt.Errorf("lite: field %q: %w", field, err)
			}
		}
		var allowedValues map[any]struct{}
		operators := defaultOperators(typ)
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
			operators = map[Operator]bool{OpEqual: true, OpNotEqual: true, OpIn: true}
		}
		hasOperator := OpHas
		if config.operatorsSet {
			allowed := make(map[Operator]bool, len(config.operators))
			hasConfigured := false
			for _, operator := range config.operators {
				base := operator
				if operator == OpHasPrefix || operator == OpHasSuffix {
					base = OpHas
				}
				if !operators[base] {
					return fmt.Errorf("lite: unsupported operator %q for field %q", operator, field)
				}
				if base == OpHas {
					if hasConfigured && hasOperator != operator {
						return fmt.Errorf("lite: field %q accepts only one ':' operation", field)
					}
					hasOperator, hasConfigured = operator, true
				}
				allowed[operator] = true
			}
			operators = allowed
		}
		c.fields[field] = fieldRule{
			typ:           typ,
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

func defaultOperators(typ Type) map[Operator]bool {
	operators := map[Operator]bool{OpEqual: true, OpNotEqual: true, OpIn: true}
	if typ == TypeString {
		operators[OpHas] = true
	}
	if rangeType(typ) {
		for _, operator := range []Operator{OpLess, OpLessEqual, OpGreater, OpGreaterEqual, OpBetween} {
			operators[operator] = true
		}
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

// Declarations contains immutable field and query rules and supports concurrent
// parsing. Construct it with NewDeclarations.
type Declarations struct {
	fields   map[string]fieldRule
	limits   Limits
	timeRule timeRule
}

// NewDeclarations registers query fields and validates all backend configuration.
// The global time option may appear before or after field declarations.
// Without field declarations, only an empty filter is accepted.
func NewDeclarations(options ...DeclarationOption) (*Declarations, error) {
	c := declarationConfig{
		fields:   make(map[string]fieldRule),
		limits:   Limits{MaxInputBytes: 8 * 1024, MaxConditions: 32, MaxInValues: 100, MaxValues: 1000},
		timeRule: timeRule{layout: time.RFC3339, location: time.UTC},
	}
	for _, option := range options {
		if option == nil {
			return nil, fmt.Errorf("lite: nil declaration option")
		}
		if err := option(&c); err != nil {
			return nil, err
		}
	}
	return &Declarations{fields: c.fields, limits: c.limits, timeRule: c.timeRule}, nil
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
