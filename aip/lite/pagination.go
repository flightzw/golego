package lite

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

type OrderField struct {
	Path   string
	Column string
	Desc   bool
}

type OrderBy struct{ Fields []OrderField }

// Request mirrors standard.Request for page-based list requests.
type Request interface {
	GetPage() int32
	GetPageSize() int32
	GetSort() string
	GetOrder() string
}

// ListRequest combines pagination, ordering and filtering accessors for list endpoints.
type ListRequest interface {
	Request
	FilterRequest
}

// ParseOrderBy parses comma-separated field names with optional asc/desc and
// validates every field against the declaration's sortable field allowlist.
// Without WithSortableFields, only an empty order is accepted.
func (p *Declarations) ParseOrderBy(input string) (OrderBy, error) {
	if p == nil || p.fields == nil {
		return OrderBy{}, fmt.Errorf("%w: declarations must be constructed with NewDeclarations", ErrInvalidOrderBy)
	}
	order, err := parseOrderBy(input)
	if err != nil {
		return OrderBy{}, err
	}
	for i, field := range order.Fields {
		if _, ok := p.sortable[field.Path]; !ok {
			return OrderBy{}, fmt.Errorf("%w: field %q is not sortable", ErrInvalidOrderBy, field.Path)
		}
		if rule, ok := p.fields[field.Path]; ok && rule.column != "" {
			order.Fields[i].Column = rule.column
		}
	}
	return order, nil
}

// ParsePaginationOptions applies this module's pagination defaults and
// validates the resulting sort field against the declaration's sortable
// field allowlist.
func (p *Declarations) ParsePaginationOptions(req Request) ([]ListOption, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: nil pagination request", ErrInvalidPagination)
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
	order, err := p.ParseOrderBy(sort + " " + direction)
	if err != nil {
		return nil, err
	}
	offset := int64(page-1) * int64(pageSize)
	if offset > int64(math.MaxInt) {
		return nil, fmt.Errorf("%w: pagination offset overflows int", ErrInvalidPagination)
	}
	return []ListOption{ListOffset(int(offset)), ListLimit(int(pageSize)), ListOrderBy(order)}, nil
}

// ParseListOptions parses pagination, ordering and filtering from a list request
// in one call, returning all corresponding ListOptions.
func (p *Declarations) ParseListOptions(req ListRequest) ([]ListOption, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: nil list request", ErrInvalidPagination)
	}
	filter, err := p.ParseFilter(req)
	if err != nil {
		return nil, err
	}
	opts, err := p.ParsePaginationOptions(req)
	if err != nil {
		return nil, err
	}
	return append(opts, ListFilter(filter)), nil
}

func parseOrderBy(input string) (OrderBy, error) {
	if strings.TrimSpace(input) == "" {
		return OrderBy{}, nil
	}
	parts := strings.Split(input, ",")
	seen := make(map[string]bool, len(parts))
	order := OrderBy{Fields: make([]OrderField, 0, len(parts))}
	for _, part := range parts {
		words := strings.Fields(part)
		if len(words) < 1 || len(words) > 2 || !validField(words[0]) {
			return OrderBy{}, fmt.Errorf("%w: invalid order field %q", ErrInvalidOrderBy, part)
		}
		field := OrderField{Path: words[0]}
		if len(words) == 2 {
			switch words[1] {
			case OrderDirectionAsc:
			case OrderDirectionDesc:
				field.Desc = true
			default:
				return OrderBy{}, fmt.Errorf("%w: invalid order direction %q", ErrInvalidOrderBy, words[1])
			}
		}
		if seen[field.Path] {
			return OrderBy{}, fmt.Errorf("%w: duplicate order field %q", ErrInvalidOrderBy, field.Path)
		}
		seen[field.Path] = true
		order.Fields = append(order.Fields, field)
	}
	return order, nil
}

func cloneOrder(order OrderBy) OrderBy { return OrderBy{Fields: slices.Clone(order.Fields)} }
