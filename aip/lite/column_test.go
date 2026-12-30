package lite_test

import (
	"errors"
	"testing"

	"github.com/flightzw/golego/aip/lite"
)

func TestFieldColumnAlias(t *testing.T) {
	declarations, err := lite.NewDeclarations(
		lite.DeclareStringIdent("question", lite.WithColumn("title")),
		lite.DeclareInt64Ident("years", lite.WithColumn("users.age")),
		lite.WithSortableFields("id", "question", "years"),
	)
	if err != nil {
		t.Fatal(err)
	}

	filter, err := declarations.Parse(`question = "hello" AND between(years, 18, 60)`)
	if err != nil {
		t.Fatal(err)
	}
	conditions := filter.Conditions()
	if len(conditions) != 3 {
		t.Fatalf("got %d conditions, want 3", len(conditions))
	}
	if conditions[0].Field != "question" || conditions[0].Column != "title" {
		t.Fatalf("condition[0] = %+v, want Field=question Column=title", conditions[0])
	}
	if conditions[1].Field != "years" || conditions[1].Column != "users.age" ||
		conditions[2].Field != "years" || conditions[2].Column != "users.age" {
		t.Fatalf("between conditions lost column alias: %+v", conditions[1:])
	}

	inFilter, err := declarations.Parse(`in(question, "a", "b")`)
	if err != nil {
		t.Fatal(err)
	}
	if got := inFilter.Conditions()[0]; got.Field != "question" || got.Column != "title" {
		t.Fatalf("in condition = %+v, want Field=question Column=title", got)
	}

	// Parse errors must always report the public field name, never the mapped column.
	for _, input := range []string{`question = 123`, `question > "a"`, `years = "abc"`} {
		_, err := declarations.Parse(input)
		var detail *lite.Error
		if !errors.As(err, &detail) {
			t.Fatalf("%s: expected *lite.Error, got %v", input, err)
		}
		if detail.Field == "title" || detail.Field == "users.age" {
			t.Fatalf("%s: error leaked column name %q", input, detail.Field)
		}
	}

	// Sortable fields reuse the declared column alias; non-declared sortable fields leave Column empty.
	order, err := declarations.ParseOrderBy("question desc, years asc, id")
	if err != nil {
		t.Fatal(err)
	}
	if len(order.Fields) != 3 ||
		order.Fields[0] != (lite.OrderField{Path: "question", Column: "title", Desc: true}) ||
		order.Fields[1] != (lite.OrderField{Path: "years", Column: "users.age", Desc: false}) ||
		order.Fields[2] != (lite.OrderField{Path: "id", Column: "", Desc: false}) {
		t.Fatalf("order = %+v", order.Fields)
	}
}

func TestColumnConfigurationValidation(t *testing.T) {
	for i, option := range []lite.DeclarationOption{
		lite.DeclareStringIdent("question", lite.WithColumn("")),
		lite.DeclareStringIdent("question", lite.WithColumn("a..b")),
		lite.DeclareStringIdent("question", lite.WithColumn("users.*")),
		lite.DeclareStringIdent("question", lite.WithColumn("title; DROP TABLE users")),
		lite.DeclareStringIdent("question", lite.WithColumn("1title")),
		lite.DeclareStringIdent("question", lite.WithColumn("title"), lite.WithColumn("other")),
	} {
		if _, err := lite.NewDeclarations(option); err == nil {
			t.Fatalf("case %d: accepted invalid column configuration", i)
		}
	}
}
