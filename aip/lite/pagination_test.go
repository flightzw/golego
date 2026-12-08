package lite_test

import (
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
		opts, err := lite.ParsePaginationOptions(tc.req)
		if err != nil {
			t.Fatal(err)
		}
		var got lite.ListOptions
		for _, opt := range opts {
			opt(&got)
		}
		order, err := lite.ParseOrderBy(tc.order)
		if err != nil {
			t.Fatal(err)
		}
		if got.Offset != tc.offset || got.Limit != tc.limit || !reflect.DeepEqual(got.OrderBy, order) {
			t.Fatalf("options = %+v, want offset=%d limit=%d order=%v", got, tc.offset, tc.limit, order)
		}
	}
	order, err := lite.ParseOrderBy("age desc, user.name asc, id")
	if err != nil || len(order.Fields) != 3 || !order.Fields[0].Desc || order.Fields[1].Desc {
		t.Fatalf("order: %+v, %v", order, err)
	}
	for _, input := range []string{"age DESC", "id,", "id, id", "id;drop", "a..b", "id asc extra"} {
		if _, err := lite.ParseOrderBy(input); err == nil {
			t.Fatal("accepted invalid order:", input)
		}
	}
	if _, err := lite.ParsePaginationOptions(nil); err == nil {
		t.Fatal("accepted nil request")
	}
	if _, err := lite.ParsePaginationOptions(request{sort: "id", order: "invalid"}); err == nil {
		t.Fatal("accepted invalid direction")
	}
}

func TestRequestFilterAndOrderCopy(t *testing.T) {
	p := parser(t)
	filter, err := lite.ParseFilter(request{filter: `age >= 18`}, p)
	if err != nil || len(filter.Conditions()) != 1 {
		t.Fatalf("request parse: %v", err)
	}
	if _, err := lite.ParseFilter(nil, p); err == nil {
		t.Fatal("accepted nil request")
	}
	order, err := lite.ParseOrderBy("age desc")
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
	declarations, err := lite.NewDeclarations(lite.DeclareIdent("age", lite.TypeInt64))
	if err != nil {
		t.Fatal(err)
	}
	text := `between(age, 18, 60)`
	fromString, err := lite.ParseFilterString(text, declarations)
	if err != nil {
		t.Fatal(err)
	}
	fromRequest, err := lite.ParseFilter(request{filter: text}, declarations)
	if err != nil || !reflect.DeepEqual(fromRequest.Conditions(), fromString.Conditions()) {
		t.Fatalf("request and string entry points differ: %v", err)
	}
	for _, declarations := range []*lite.Declarations{nil, {}} {
		if _, err := lite.ParseFilterString(text, declarations); err == nil {
			t.Fatal("accepted uninitialized declarations")
		}
	}
}
