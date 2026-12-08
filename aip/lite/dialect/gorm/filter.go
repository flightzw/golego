package litegorm

import (
	"fmt"
	"strings"

	"github.com/flightzw/golego/aip/lite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FilterOption func(*filterOptions)
type filterOptions struct{ fields FieldMap }

func WithFilterFieldMap(fields FieldMap) FilterOption {
	fields = copyFields(fields)
	return func(o *filterOptions) { o.fields = fields }
}

// ApplyFilter binds all values and quotes columns. Translation errors are
// reported through DB.Error before query execution; an empty filter is a no-op.
func ApplyFilter(filter lite.Filter, options ...FilterOption) func(*gorm.DB) *gorm.DB {
	var config filterOptions
	var err error
	for _, option := range options {
		if option == nil {
			err = fmt.Errorf("nil filter option")
			break
		}
		option(&config)
	}
	var predicates []clause.Expression
	if err == nil {
		for _, condition := range filter.Conditions() {
			var predicate clause.Expression
			predicate, err = translate(condition, config.fields)
			if err != nil {
				break
			}
			predicates = append(predicates, predicate)
		}
	}
	return func(db *gorm.DB) *gorm.DB {
		if err != nil {
			_ = db.AddError(fmt.Errorf("%w: translate filter: %w", ErrInvalidQuery, err))
			return db
		}
		if len(predicates) == 0 {
			return db
		}
		return db.Where(clause.And(predicates...))
	}
}

func translate(condition lite.Condition, fields FieldMap) (clause.Expression, error) {
	c, err := column(condition.Field, fields)
	if err != nil {
		return nil, err
	}
	if len(condition.Values) == 0 {
		return nil, fmt.Errorf("missing condition values")
	}
	comparison := clause.Eq{Column: c, Value: condition.Values[0]}
	switch condition.Operator {
	case lite.OpEqual:
		return comparison, nil
	case lite.OpNotEqual:
		return clause.Neq(comparison), nil
	case lite.OpLess:
		return clause.Lt(comparison), nil
	case lite.OpLessEqual:
		return clause.Lte(comparison), nil
	case lite.OpGreater:
		return clause.Gt(comparison), nil
	case lite.OpGreaterEqual:
		return clause.Gte(comparison), nil
	case lite.OpIn:
		return clause.IN{Column: c, Values: condition.Values}, nil
	case lite.OpHas, lite.OpHasPrefix, lite.OpHasSuffix:
		value, ok := condition.Values[0].(string)
		if !ok {
			return nil, fmt.Errorf("string matching requires a string")
		}
		value = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
		switch condition.Operator {
		case lite.OpHas:
			value = "%" + value + "%"
		case lite.OpHasPrefix:
			value += "%"
		case lite.OpHasSuffix:
			value = "%" + value
		}
		return clause.Expr{SQL: "? LIKE ? ESCAPE '!'", Vars: []any{c, value}}, nil
	default:
		return nil, fmt.Errorf("unsupported operator %q", condition.Operator)
	}
}
