package standard

import (
	"fmt"

	"go.einride.tech/aip/filtering"
	"go.einride.tech/aip/ordering"
)

type Request interface {
	GetPage() int32
	GetPageSize() int32
	GetSort() string
	GetOrder() string
}

func ParsePaginationOptions(req Request) ([]ListOption, error) {
	var (
		sort, direction = req.GetSort(), req.GetOrder()
		page            = max(1, req.GetPage())
		pageSize        = min(req.GetPageSize(), MaxPageSizeLimit)
	)
	if sort == "" {
		sort = DefaultSortField
	}
	if direction == "" {
		direction = DefaultOrderDirection
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	var orderBy ordering.OrderBy
	if err := orderBy.UnmarshalString(sort + " " + direction); err != nil {
		return nil, fmt.Errorf("invalid sort rule: %w", err)
	}
	return []ListOption{
		ListOffset(int(int64(page-1) * int64(pageSize))),
		ListLimit(int(pageSize)),
		ListOrderBy(orderBy),
	}, nil
}

func ParseFilter(req filtering.Request, decl *filtering.Declarations) (filtering.Filter, error) {
	filter, err := filtering.ParseFilterString(req.GetFilter(), decl)
	if err != nil {
		return filter, fmt.Errorf("invalid filter string: %w", err)
	}
	return filter, nil
}
