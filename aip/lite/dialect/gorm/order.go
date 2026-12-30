package litegorm

import (
	"fmt"

	"github.com/flightzw/golego/aip/lite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OrderByOption func(*orderByOptions)
type orderByOptions struct{ fields FieldMap }

func WithOrderByFieldMap(fields FieldMap) OrderByOption {
	fields = copyFields(fields)
	return func(o *orderByOptions) { o.fields = fields }
}

func ApplyOrderBy(order lite.OrderBy, options ...OrderByOption) func(*gorm.DB) *gorm.DB {
	var config orderByOptions
	for _, option := range options {
		option(&config)
	}
	var err error
	columns := make([]clause.OrderByColumn, 0, len(order.Fields))
	for _, field := range order.Fields {
		var c clause.Column
		c, err = resolveColumn(field.Path, field.Column, config.fields)
		if err != nil {
			break
		}
		columns = append(columns, clause.OrderByColumn{Column: c, Desc: field.Desc})
	}
	return func(db *gorm.DB) *gorm.DB {
		if err != nil {
			_ = db.AddError(fmt.Errorf("%w: translate order: %w", ErrInvalidQuery, err))
			return db
		}
		if len(columns) == 0 {
			return db
		}
		return db.Order(clause.OrderBy{Columns: columns})
	}
}
