package lite

import (
	"fmt"
	"slices"
	"strings"
)

type OrderField struct {
	Path string
	Desc bool
}

type OrderBy struct{ Fields []OrderField }

// ParseOrderBy parses comma-separated field names with optional asc/desc.
// Ordering is independent of the filter schema; adapters validate column paths.
func ParseOrderBy(input string) (OrderBy, error) {
	var order OrderBy
	if strings.TrimSpace(input) == "" {
		return order, nil
	}
	seen := make(map[string]bool)
	for _, part := range strings.Split(input, ",") {
		words := strings.Fields(part)
		if len(words) < 1 || len(words) > 2 || !validField(words[0]) {
			return OrderBy{}, fmt.Errorf("lite: invalid order field %q", part)
		}
		field := OrderField{Path: words[0]}
		if len(words) == 2 {
			switch words[1] {
			case OrderDirectionAsc:
			case OrderDirectionDesc:
				field.Desc = true
			default:
				return OrderBy{}, fmt.Errorf("lite: invalid order direction %q", words[1])
			}
		}
		if seen[field.Path] {
			return OrderBy{}, fmt.Errorf("lite: duplicate order field %q", field.Path)
		}
		seen[field.Path] = true
		order.Fields = append(order.Fields, field)
	}
	return order, nil
}

// UnmarshalString replaces the order only on successful parsing.
func (o *OrderBy) UnmarshalString(input string) error {
	parsed, err := ParseOrderBy(input)
	if err != nil {
		return err
	}
	*o = parsed
	return nil
}

func cloneOrder(order OrderBy) OrderBy { return OrderBy{Fields: slices.Clone(order.Fields)} }

// Request mirrors standard.Request for page-based list requests.
type Request interface {
	GetPage() int32
	GetPageSize() int32
	GetSort() string
	GetOrder() string
}

// ParsePaginationOptions applies this module's pagination defaults.
func ParsePaginationOptions(req Request) ([]ListOption, error) {
	if req == nil {
		return nil, fmt.Errorf("lite: nil pagination request")
	}
	sort, direction := req.GetSort(), req.GetOrder()
	page := max(1, req.GetPage())
	pageSize := min(req.GetPageSize(), MaxPageSizeLimit)
	if sort == "" {
		sort = DefaultSortField
	}
	if direction == "" {
		direction = DefaultOrderDirection
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	order, err := ParseOrderBy(sort + " " + direction)
	if err != nil {
		return nil, err
	}
	offset := int64(page-1) * int64(pageSize)
	if offset > int64(int(^uint(0)>>1)) {
		return nil, fmt.Errorf("lite: pagination offset overflows int")
	}
	return []ListOption{ListOffset(int(offset)), ListLimit(int(pageSize)), ListOrderBy(order)}, nil
}
