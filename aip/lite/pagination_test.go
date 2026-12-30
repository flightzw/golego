package lite_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/flightzw/golego/aip/lite"
)

type request struct {
	page, size  int32
	sort, order string
	filter      string
}

func (r request) GetPage() int32     { return r.page }
func (r request) GetPageSize() int32 { return r.size }
func (r request) GetSort() string    { return r.sort }
func (r request) GetOrder() string   { return r.order }
func (r request) GetFilter() string  { return r.filter }

func TestPaginationAndOrder(t *testing.T) {
	p := parser(t, lite.WithSortableFields("id", "age", "user.name"))
	for _, tc := range []struct {
		req           request
		offset, limit int
		order         string
	}{
		{request{}, 0, int(lite.DefaultPageSize), lite.DefaultSortField + " " + lite.DefaultOrderDirection},
		{request{page: 3, size: 10, sort: "age", order: "desc"}, 20, 10, "age desc"},
		{request{page: -2, size: -1}, 0, int(lite.DefaultPageSize), lite.DefaultSortField + " " + lite.DefaultOrderDirection},
		{request{page: 2, size: lite.MaxPageSizeLimit + 10}, int(lite.MaxPageSizeLimit), int(lite.MaxPageSizeLimit), lite.DefaultSortField + " " + lite.DefaultOrderDirection},
	} {
		opts, err := p.ParsePaginationOptions(tc.req)
		if err != nil {
			t.Fatal(err)
		}
		var got lite.ListOptions
		for _, opt := range opts {
			opt(&got)
		}
		order, err := p.ParseOrderBy(tc.order)
		if err != nil {
			t.Fatal(err)
		}
		if got.Offset != tc.offset || got.Limit != tc.limit || !reflect.DeepEqual(got.OrderBy, order) {
			t.Fatalf("options = %+v, want offset=%d limit=%d order=%v", got, tc.offset, tc.limit, order)
		}
	}
	order, err := p.ParseOrderBy("age desc, user.name asc, id")
	if err != nil || len(order.Fields) != 3 || !order.Fields[0].Desc || order.Fields[1].Desc {
		t.Fatalf("order: %+v, %v", order, err)
	}
	for _, input := range []string{"age DESC", "id,", "id, id", "id;drop", "a..b", "id asc extra"} {
		if _, err := p.ParseOrderBy(input); !errors.Is(err, lite.ErrInvalidOrderBy) {
			t.Fatalf("accepted invalid order %q: %v", input, err)
		}
	}
	if _, err := p.ParsePaginationOptions(nil); !errors.Is(err, lite.ErrInvalidPagination) {
		t.Fatalf("accepted nil request: %v", err)
	}
	if _, err := p.ParsePaginationOptions(request{sort: "id", order: "invalid"}); !errors.Is(err, lite.ErrInvalidOrderBy) {
		t.Fatalf("accepted invalid direction: %v", err)
	}
}

func TestRequestFilterAndOrderCopy(t *testing.T) {
	p := parser(t, lite.WithSortableFields("age"))
	filter, err := p.ParseFilter(request{filter: `age >= 18`})
	if err != nil || len(filter.Conditions()) != 1 {
		t.Fatalf("request parse: %v", err)
	}
	if _, err := p.ParseFilter(nil); err == nil {
		t.Fatal("accepted nil request")
	}
	order, err := p.ParseOrderBy("age desc")
	if err != nil {
		t.Fatal(err)
	}
	option := lite.ListOrderBy(order)
	order.Fields[0].Path = "changed"
	var first, second lite.ListOptions
	option(&first)
	first.OrderBy.Fields[0].Path = "also_changed"
	option(&second)
	if second.OrderBy.Fields[0].Path != "age" {
		t.Fatal("order option shares caller slices")
	}
}

func TestDeclarationEntryPoints(t *testing.T) {
	declarations, err := lite.NewDeclarations(
		lite.DeclareIdent("age", lite.TypeInt64),
		lite.WithSortableFields("id", "age"),
	)
	if err != nil {
		t.Fatal(err)
	}
	text := `between(age, 18, 60)`
	fromString, err := declarations.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	fromRequest, err := declarations.ParseFilter(request{filter: text})
	if err != nil || !reflect.DeepEqual(fromRequest.Conditions(), fromString.Conditions()) {
		t.Fatalf("request and string entry points differ: %v", err)
	}
	opts, err := declarations.ParseListOptions(request{page: 2, size: 10, sort: "age", order: "asc", filter: text})
	if err != nil {
		t.Fatal(err)
	}
	var got lite.ListOptions
	for _, opt := range opts {
		opt(&got)
	}
	if got.Offset != 10 || got.Limit != 10 || len(got.OrderBy.Fields) != 1 || got.OrderBy.Fields[0].Path != "age" ||
		!reflect.DeepEqual(got.Filter.Conditions(), fromString.Conditions()) {
		t.Fatalf("ParseListOptions = %+v", got)
	}
	if _, err := declarations.ParseListOptions(nil); !errors.Is(err, lite.ErrInvalidPagination) {
		t.Fatalf("accepted nil list request: %v", err)
	}
	if _, err := declarations.ParseListOptions(request{filter: `unknown = 1`}); !errors.Is(err, lite.ErrInvalidFilter) {
		t.Fatalf("accepted invalid filter in ParseListOptions: %v", err)
	}
	if _, err := declarations.ParseListOptions(request{sort: "unknown"}); !errors.Is(err, lite.ErrInvalidOrderBy) {
		t.Fatalf("accepted non-sortable field in ParseListOptions: %v", err)
	}
	for _, declarations := range []*lite.Declarations{nil, {}} {
		if _, err := declarations.Parse(text); !errors.Is(err, lite.ErrInvalidFilter) {
			t.Fatal("accepted uninitialized declarations")
		}
		if _, err := declarations.ParseFilter(request{filter: text}); !errors.Is(err, lite.ErrInvalidFilter) {
			t.Fatal("uninitialized declarations accepted filter request")
		}
		if _, err := declarations.ParseOrderBy(""); !errors.Is(err, lite.ErrInvalidOrderBy) {
			t.Fatal("uninitialized declarations accepted order")
		}
		if _, err := declarations.ParsePaginationOptions(request{}); !errors.Is(err, lite.ErrInvalidOrderBy) {
			t.Fatal("uninitialized declarations accepted pagination")
		}
		if _, err := declarations.ParseListOptions(request{}); !errors.Is(err, lite.ErrInvalidFilter) {
			t.Fatal("uninitialized declarations accepted list options")
		}
	}
}

func TestSortableFieldsAllowlist(t *testing.T) {
	// Sortable fields are independent of filter declarations and order-independent.
	declarations, err := lite.NewDeclarations(
		lite.WithSortableFields("id", "created_at", "user.name", "id"),
		lite.DeclareInt64Ident("age"),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Empty order is always allowed.
	if order, err := declarations.ParseOrderBy("   "); err != nil || len(order.Fields) != 0 {
		t.Fatalf("empty order rejected: %+v, %v", order, err)
	}
	order, err := declarations.ParseOrderBy("created_at desc, user.name asc, id")
	if err != nil || len(order.Fields) != 3 || !order.Fields[0].Desc || order.Fields[1].Desc {
		t.Fatalf("allowed order rejected: %+v, %v", order, err)
	}

	// Undeclared sortable fields (including filter-only fields) are rejected.
	for _, input := range []string{"age desc", "id asc, age desc", "unknown"} {
		if _, err := declarations.ParseOrderBy(input); err == nil {
			t.Fatalf("accepted non-sortable order %q", input)
		}
	}

	// Pagination with Declarations validates both explicit and default sort fields.
	opts, err := declarations.ParsePaginationOptions(request{page: 2, size: 10, sort: "created_at", order: "asc"})
	if err != nil {
		t.Fatal(err)
	}
	var got lite.ListOptions
	for _, opt := range opts {
		opt(&got)
	}
	if got.Offset != 10 || got.Limit != 10 || len(got.OrderBy.Fields) != 1 || got.OrderBy.Fields[0].Path != "created_at" || got.OrderBy.Fields[0].Desc {
		t.Fatalf("unexpected pagination options: %+v", got)
	}
	// Empty sort falls back to DefaultSortField ("id"), which is in the allowlist.
	if _, err := declarations.ParsePaginationOptions(request{}); err != nil {
		t.Fatalf("default sort rejected when allowed: %v", err)
	}
	if _, err := declarations.ParsePaginationOptions(request{sort: "age", order: "desc"}); err == nil {
		t.Fatal("accepted non-sortable pagination sort field")
	}

	// Without WithSortableFields, all non-empty orders are rejected.
	strict, err := lite.NewDeclarations(lite.DeclareInt64Ident("id"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strict.ParseOrderBy(""); err != nil {
		t.Fatalf("empty order rejected: %v", err)
	}
	if _, err := strict.ParseOrderBy("id desc"); !errors.Is(err, lite.ErrInvalidOrderBy) {
		t.Fatalf("accepted order without sortable allowlist: %v", err)
	}
	if _, err := strict.ParsePaginationOptions(request{}); !errors.Is(err, lite.ErrInvalidOrderBy) {
		t.Fatalf("accepted pagination without default sort in allowlist: %v", err)
	}
}

func TestSortableFieldsConfigurationValidationAndCopy(t *testing.T) {
	for _, options := range [][]lite.DeclarationOption{
		{lite.WithSortableFields()},
		{lite.WithSortableFields("")},
		{lite.WithSortableFields("a..b")},
		{lite.WithSortableFields("AND")},
		{lite.WithSortableFields("id;drop")},
		{lite.WithSortableFields("id"), lite.WithSortableFields("created_at")},
	} {
		if _, err := lite.NewDeclarations(options...); err == nil {
			t.Fatal("accepted invalid sortable fields configuration")
		}
	}

	fields := []string{"id"}
	option := lite.WithSortableFields(fields...)
	fields[0] = "age"
	declarations, err := lite.NewDeclarations(option)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := declarations.ParseOrderBy("id desc"); err != nil {
		t.Fatal(err)
	}
	if _, err := declarations.ParseOrderBy("age desc"); err == nil {
		t.Fatal("caller mutation changed sortable allowlist")
	}
}
