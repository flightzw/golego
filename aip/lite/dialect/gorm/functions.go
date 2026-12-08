package litegorm

import (
	"fmt"
	"slices"

	"github.com/flightzw/golego/aip/lite"
	"gorm.io/gorm"
)

// FindByPage executes a paginated query and returns the total number of records
// matching the filter. Like standard, it runs Find before clearing pagination
// for Count, allowing GORM to infer the model from dest.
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
	db = db.Scopes(ApplyFilter(options.Filter), ApplyOrderBy(options.OrderBy))
	if err := db.Offset(options.Offset).Limit(options.Limit).Find(dest).Error; err != nil {
		return 0, fmt.Errorf("db.Find: %w", err)
	}
	if err := db.Offset(-1).Limit(-1).Count(&total).Error; err != nil {
		return 0, fmt.Errorf("db.Count: %w", err)
	}
	return total, nil
}
