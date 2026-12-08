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
	var err error
	for _, option := range options {
		if option == nil {
			err = fmt.Errorf("nil order option")
			break
		}
		option(&config)
	}
	var columns []clause.OrderByColumn
	if err == nil {
		for _, field := range order.Fields {
			var c clause.Column
			c, err = column(field.Path, config.fields)
			if err != nil {
				break
			}
			columns = append(columns, clause.OrderByColumn{Column: c, Desc: field.Desc})
		}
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
