package litegorm

import (
	"fmt"
	"slices"

	"github.com/flightzw/golego/aip/lite"
	"gorm.io/gorm"
)

// FindByPage executes a paginated query and returns the total number of records
// matching the filter. Ordering is applied only to the Find query, while Count
// runs with the filter and inferred model without ORDER BY.
func FindByPage(db *gorm.DB, dest any, opts ...lite.ListOption) (total int64, err error) {
	options := lite.ListOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 {
		options.Offset = 0
	}
	if options.Limit <= 0 {
		options.Limit = int(lite.DefaultPageSize)
	}
	if !slices.ContainsFunc(options.OrderBy.Fields, func(field lite.OrderField) bool {
		return field.Path == lite.DefaultSortField
	}) {
		options.OrderBy.Fields = append(options.OrderBy.Fields, lite.OrderField{Path: lite.DefaultSortField})
	}
	filtered := db.Scopes(ApplyFilter(options.Filter))
	if err := filtered.Session(&gorm.Session{}).
		Scopes(ApplyOrderBy(options.OrderBy)).
		Offset(options.Offset).
		Limit(options.Limit).
		Find(dest).Error; err != nil {
		return 0, fmt.Errorf("db.Find: %w", err)
	}
	countDB := filtered.Session(&gorm.Session{})
	if countDB.Statement.Model == nil && countDB.Statement.Table == "" {
		countDB = countDB.Model(dest)
	}
	if err := countDB.Count(&total).Error; err != nil {
		return 0, fmt.Errorf("db.Count: %w", err)
	}
	return total, nil
}
