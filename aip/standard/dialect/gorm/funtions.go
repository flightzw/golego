package aipgorm

import (
	"fmt"
	"slices"

	"go.einride.tech/aip/ordering"
	"gorm.io/gorm"

	"github.com/flightzw/golego/aip/standard"
)

// FindByPage executes a paginated query with the given options and returns the total number of records matching the filter.
func FindByPage(db *gorm.DB, dest any, opts ...standard.ListOption) (total int64, err error) {
	options := standard.ListOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 {
		options.Offset = 0
	}
	if options.Limit <= 0 {
		options.Limit = int(standard.DefaultPageSize)
	}
	if !slices.ContainsFunc(options.OrderBy.Fields, func(field ordering.Field) bool {
		return field.Path == standard.DefaultSortField
	}) {
		options.OrderBy.Fields = append(options.OrderBy.Fields, ordering.Field{Path: standard.DefaultSortField})
	}
	db = db.Scopes(ApplyFilter(options.Filter), ApplyOrderBy(options.OrderBy))
	if err := db.Offset(options.Offset).Limit(options.Limit).Find(dest).Error; err != nil {
		return 0, fmt.Errorf("db.Find: %w", err)
	}
	if err := db.Offset(-1).Limit(-1).Count(&total).Error; err != nil {
		return 0, fmt.Errorf("db.Count: %w", err)
	}
	return total, nil
}
