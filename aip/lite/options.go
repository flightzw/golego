package lite

// ListOption configures a paginated list query.
type ListOption func(*ListOptions)

type ListOptions struct {
	Filter  Filter
	OrderBy OrderBy
	Offset  int
	Limit   int
}

func ListFilter(filter Filter) ListOption { return func(o *ListOptions) { o.Filter = filter } }

// ListOrderBy copies the order so later caller changes cannot alter this option.
func ListOrderBy(order OrderBy) ListOption {
	order = cloneOrder(order)
	return func(o *ListOptions) { o.OrderBy = cloneOrder(order) }
}

func ListOffset(offset int) ListOption { return func(o *ListOptions) { o.Offset = offset } }
func ListLimit(limit int) ListOption   { return func(o *ListOptions) { o.Limit = limit } }
