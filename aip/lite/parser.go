package lite

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// FilterRequest is implemented by requests containing a filter string.
type FilterRequest interface{ GetFilter() string }

// Parse validates the complete input and returns immutable AND conditions.
// Any error returns a zero Filter; callers must handle errors before querying.
func (p *Declarations) Parse(input string) (Filter, error) {
	if p == nil || p.fields == nil {
		return Filter{}, filterError(KindSyntax, 0, "", "declarations must be constructed with NewDeclarations")
	}
	if len(input) > p.limits.MaxInputBytes {
		return Filter{}, filterError(KindLimit, p.limits.MaxInputBytes, "", "input exceeds byte limit")
	}
	if !utf8.ValidString(input) {
		return Filter{}, filterError(KindSyntax, 0, "", "input must be valid UTF-8")
	}
	s := parseState{parser: p, lexer: lexer{input: input}, fields: make(map[string]fieldState)}
	s.next()
	if s.current.kind != "eof" {
		for s.err == nil {
			s.condition()
			if s.err != nil || s.current.kind == "eof" {
				break
			}
			if s.current.kind != "word" || s.current.text != "AND" {
				s.fail(KindSyntax, s.current.pos, "", "expected AND or end of input")
				break
			}
			s.next()
		}
	}
	if s.err != nil {
		return Filter{}, s.err
	}
	return Filter{conditions: s.conditions}, nil
}

// ParseFilter parses a request's filter string against the field declarations.
// Any error returns a zero Filter; callers must handle errors before querying.
func (p *Declarations) ParseFilter(req FilterRequest) (Filter, error) {
	if req == nil {
		return Filter{}, filterError(KindSyntax, 0, "", "nil filter request")
	}
	return p.Parse(req.GetFilter())
}

type bound struct {
	op    Operator
	value any
}

type fieldState struct {
	exclusive bool
	lower     *bound
	upper     *bound
}

type parseState struct {
	parser     *Declarations
	lexer      lexer
	current    token
	err        error
	conditions []Condition
	fields     map[string]fieldState
	values     int
}

func (s *parseState) next() {
	if s.err == nil {
		s.current, s.err = s.lexer.next()
	}
}

func (s *parseState) fail(kind ErrorKind, pos int, field, message string) {
	if s.err == nil {
		s.err = filterError(kind, pos, field, message)
	}
}

func (s *parseState) expect(kind string) {
	if s.current.kind != kind {
		s.fail(KindSyntax, s.current.pos, "", "expected "+kind)
		return
	}
	s.next()
}

func (s *parseState) field() (token, fieldRule) {
	t := s.current
	if t.kind != "word" || !validField(t.text) {
		s.fail(KindSyntax, t.pos, t.text, "expected field name")
		return t, fieldRule{}
	}
	rule, ok := s.parser.fields[t.text]
	if !ok {
		s.fail(KindField, t.pos, t.text, "unregistered field")
		return t, fieldRule{}
	}
	s.next()
	return t, rule
}

func (s *parseState) condition() {
	if s.current.kind == "word" && (s.current.text == "in" || s.current.text == "between") {
		s.function()
		return
	}
	field, rule := s.field()
	if s.err != nil {
		return
	}
	op, ok := tokenOperator(s.current.kind)
	if !ok {
		s.fail(KindSyntax, s.current.pos, field.text, "expected comparison operator")
		return
	}
	switch op {
	case OpEqual, OpNotEqual:
	case OpHas:
		if rule.typ != TypeString {
			s.fail(KindType, s.current.pos, field.text, "':' requires a string field")
			return
		}
		op = rule.hasOperator
	case OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
		if !rangeType(rule.typ) {
			s.fail(KindType, s.current.pos, field.text, "range comparisons require a number, date or date/time")
			return
		}
	}
	s.checkOperator(field, rule, op, s.current.pos)
	s.next()
	value := s.value(field.text, rule)
	if s.err == nil {
		s.add(field, []Condition{{Field: field.text, Column: rule.column, Type: rule.typ, Operator: op,
			Values: []any{value}}}, false, field.pos)
	}
}

func (s *parseState) function() {
	callPos := s.current.pos
	name := s.current.text
	s.next()
	s.expect("(")
	field, rule := s.field()
	if s.err != nil {
		return
	}
	if name == "between" && !rangeType(rule.typ) {
		s.fail(KindType, field.pos, field.text, "between requires a number, date or date/time")
		return
	}
	op := OpIn
	if name == "between" {
		op = OpBetween
	}
	s.checkOperator(field, rule, op, callPos)
	if s.err != nil {
		return
	}
	s.expect(",")
	var values []any
	upperPos := field.pos
	for s.err == nil {
		if len(values) >= s.parser.limits.MaxValues-s.values {
			s.fail(KindLimit, s.current.pos, field.text, "total value limit exceeded")
			break
		}
		if name == "in" && len(values) >= s.parser.limits.MaxInValues {
			s.fail(KindLimit, s.current.pos, field.text, "in exceeds candidate limit")
			break
		}
		if name == "between" && len(values) == 1 {
			upperPos = s.current.pos
		}
		values = append(values, s.value(field.text, rule))
		if s.err != nil {
			return
		}
		if name == "between" {
			if len(values) == 1 {
				s.expect(",")
				continue
			}
			break
		}
		if s.current.kind != "," {
			break
		}
		s.next()
	}
	s.expect(")")
	if s.err != nil {
		return
	}
	if name == "in" {
		s.add(field, []Condition{{Field: field.text, Column: rule.column, Type: rule.typ, Operator: OpIn, Values: values}}, false, field.pos)
		return
	}
	s.add(field, []Condition{
		{Field: field.text, Column: rule.column, Type: rule.typ, Operator: OpGreaterEqual, Values: values[:1]},
		{Field: field.text, Column: rule.column, Type: rule.typ, Operator: OpLessEqual, Values: values[1:]},
	}, true, upperPos)
}

func (s *parseState) checkOperator(field token, rule fieldRule, operator Operator, pos int) {
	if rule.operators&operator == 0 {
		s.fail(KindOperator, pos, field.text, "operator "+strconv.Quote(operator.String())+" is not allowed")
	}
}

func (s *parseState) value(field string, rule fieldRule) any {
	if s.err != nil {
		return nil
	}
	t := s.current
	var value any
	var err error
	switch rule.typ {
	case TypeString:
		if t.kind == "string" {
			value = t.text
		}
	case TypeDateTime:
		if t.kind == "string" {
			value, err = parseDateTime(t.text, s.parser.timeRule)
		}
	case TypeDate:
		if t.kind == "string" {
			value, err = ParseDate(t.text)
		}
	case TypeBool:
		if t.kind == "word" && (t.text == "true" || t.text == "false") {
			value = t.text == "true"
		}
	case TypeInt64:
		if t.kind == "number" && !strings.ContainsAny(t.text, ".eE") {
			value, err = strconv.ParseInt(t.text, 10, 64)
		}
	case TypeUint64:
		if t.kind == "number" && !strings.ContainsAny(t.text, "-.eE") {
			value, err = strconv.ParseUint(t.text, 10, 64)
		}
	case TypeFloat64:
		if t.kind == "number" {
			var parsed float64
			parsed, err = strconv.ParseFloat(t.text, 64)
			if math.IsInf(parsed, 0) || math.IsNaN(parsed) {
				err = fmt.Errorf("non-finite number")
			}
			value = parsed
		}
	}
	if err != nil || value == nil {
		message := "expected a literal matching the declared field type"
		switch rule.typ {
		case TypeDateTime:
			message = "expected date/time layout " + strconv.Quote(s.parser.timeRule.layout) + " or date YYYY-MM-DD"
		case TypeDate:
			message = "expected YYYY-MM-DD, RFC3339 or DateTime convertible to a date"
		}
		s.fail(KindType, t.pos, field, message)
		return nil
	}
	if len(rule.allowedValues) > 0 {
		if _, ok := rule.allowedValues[value]; !ok {
			s.fail(KindValue, t.pos, field, "value is not allowed")
			return nil
		}
	}
	s.next()
	return value
}

func (s *parseState) add(field token, conditions []Condition, between bool, rangePos int) {
	state, used := s.fields[field.text]
	if between && used {
		s.fail(KindConflict, field.pos, field.text, "between cannot share a field with another condition")
		return
	}
	count := 0
	for _, condition := range conditions {
		count += len(condition.Values)
		b := &bound{op: condition.Operator, value: condition.Values[0]}
		switch condition.Operator {
		case OpGreater, OpGreaterEqual:
			if state.exclusive || state.lower != nil {
				s.fail(KindConflict, field.pos, field.text, "duplicate lower bound or mixed query modes")
				return
			}
			state.lower = b
		case OpLess, OpLessEqual:
			if state.exclusive || state.upper != nil {
				s.fail(KindConflict, field.pos, field.text, "duplicate upper bound or mixed query modes")
				return
			}
			state.upper = b
		default:
			if used {
				s.fail(KindConflict, field.pos, field.text, "field already used by another condition")
				return
			}
			state.exclusive = true
		}
	}
	if state.lower != nil && state.upper != nil {
		order, ok := compareValues(state.lower.value, state.upper.value)
		if !ok || order > 0 || order == 0 && (state.lower.op != OpGreaterEqual || state.upper.op != OpLessEqual) {
			s.fail(KindRange, rangePos, field.text, "invalid interval endpoints")
			return
		}
	}
	if len(s.conditions)+len(conditions) > s.parser.limits.MaxConditions || s.values+count > s.parser.limits.MaxValues {
		s.fail(KindLimit, field.pos, field.text, "condition or total value limit exceeded")
		return
	}
	s.fields[field.text] = state
	s.values += count
	s.conditions = append(s.conditions, conditions...)
}

func tokenOperator(kind string) (Operator, bool) {
	switch kind {
	case "=":
		return OpEqual, true
	case "!=":
		return OpNotEqual, true
	case "<":
		return OpLess, true
	case "<=":
		return OpLessEqual, true
	case ">":
		return OpGreater, true
	case ">=":
		return OpGreaterEqual, true
	case ":":
		return OpHas, true
	default:
		return 0, false
	}
}

func rangeType(typ Type) bool {
	return typ == TypeInt64 || typ == TypeUint64 || typ == TypeFloat64 || typ == TypeDateTime || typ == TypeDate
}

func compareValues(left, right any) (int, bool) {
	switch value := left.(type) {
	case int64:
		r, ok := right.(int64)
		return cmp.Compare(value, r), ok
	case uint64:
		r, ok := right.(uint64)
		return cmp.Compare(value, r), ok
	case float64:
		r, ok := right.(float64)
		return cmp.Compare(value, r), ok
	case time.Time:
		r, ok := right.(time.Time)
		return value.Compare(r), ok
	case Date:
		r, ok := right.(Date)
		return value.compare(r), ok
	default:
		return 0, false
	}
}
