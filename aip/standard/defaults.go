package standard

const (
	OrderDirectionAsc  = "asc"
	OrderDirectionDesc = "desc"
)

// Pagination defaults are local to this module. Configure them during startup,
// before concurrently parsing requests or executing paginated queries.
var (
	DefaultSortField      string = "id"
	DefaultOrderDirection string = OrderDirectionDesc
	DefaultPageSize       int32  = 20
	MaxPageSizeLimit      int32  = 1000
)
