package lite_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/flightzw/golego/aip/lite"
)

func TestDefaultFieldOperators(t *testing.T) {
	for _, tc := range []struct {
		typ     lite.Type
		value   string
		declare func(string, ...lite.IdentOption) lite.DeclarationOption
	}{
		{lite.TypeString, `"alice"`, lite.DeclareStringIdent}, {lite.TypeBool, "true", lite.DeclareBoolIdent},
		{lite.TypeInt64, "18", lite.DeclareInt64Ident}, {lite.TypeUint64, "18", lite.DeclareUint64Ident}, {lite.TypeFloat64, "1.5", lite.DeclareFloat64Ident},
		{lite.TypeDateTime, `"2026-12-08T00:00:00Z"`, lite.DeclareDateTimeIdent},
		{lite.TypeDate, `"2026-12-08"`, lite.DeclareDateIdent},
	} {
		t.Run(fmt.Sprint(tc.typ), func(t *testing.T) {
			declarations, err := lite.NewDeclarations(tc.declare("field"))
			if err != nil {
				t.Fatal(err)
			}
			inputs := []string{"field = " + tc.value, "field != " + tc.value,
				"in(field, " + tc.value + ")"}
			if tc.typ == lite.TypeString {
				inputs = append(inputs, "field : "+tc.value)
			} else if tc.typ != lite.TypeBool {
				for _, operator := range []string{"<", "<=", ">", ">="} {
					inputs = append(inputs, "field "+operator+" "+tc.value)
				}
				inputs = append(inputs, "between(field, "+tc.value+", "+tc.value+")")
			}
			for _, input := range inputs {
				if _, err := lite.ParseFilterString(input, declarations); err != nil {
					t.Fatalf("default operation %s rejected: %v", input, err)
				}
			}
		})
	}
}

func TestFieldOperatorOverrides(t *testing.T) {
	declarations, err := lite.NewDeclarations(
		lite.DeclareStringIdent("name",
			lite.WithOperators(lite.OpEqual, lite.OpHasPrefix)),
		lite.DeclareInt64Ident("age",
			lite.WithOperators(lite.OpGreaterEqual, lite.OpLessEqual)),
		lite.DeclareDateTimeIdent("interval", lite.WithOperators(lite.OpBetween)),
		lite.DeclareIdent("ids", lite.TypeInt64, lite.WithOperators(lite.OpIn)),
		lite.DeclareIdent("closed", lite.TypeInt64, lite.WithOperators()),
		lite.DeclareIdent("free", lite.TypeInt64),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		`name = "alice"`, `name : "ali"`, `age >= 18 AND age <= 60`,
		`between(interval, "2026-12-08T00:00:00Z", "2026-12-09T00:00:00Z")`,
		`in(ids, 1, 2)`, `free != 1`, `between(free, 1, 2)`,
	} {
		if _, err := lite.ParseFilterString(input, declarations); err != nil {
			t.Fatalf("allowed operation %s rejected: %v", input, err)
		}
	}
	for _, input := range []string{
		`name != "alice"`, `in(name, "alice")`, `age > 18`, `age = 18`,
		`between(age, 18, 60)`, `interval >= "2026-12-08T00:00:00Z"`,
		`ids = 1`, `closed = 1`, `in(closed, 1)`, `between(closed, 1, 2)`,
		`name = "alice" AND age > 18`,
	} {
		filter, err := lite.ParseFilterString(input, declarations)
		var detail *lite.Error
		if !errors.Is(err, lite.ErrInvalidFilter) || !errors.As(err, &detail) || detail.Kind != lite.KindOperator {
			t.Fatalf("%s: error = %v, want operator error", input, err)
		}
		if len(filter.Conditions()) != 0 {
			t.Fatal("disallowed operation returned partial filter")
		}
	}
}

func TestOperatorConfigurationValidation(t *testing.T) {
	var nilOption lite.IdentOption
	for _, option := range []lite.DeclarationOption{
		lite.DeclareIdent("name", lite.TypeString, nil),
		lite.DeclareIdent("name", lite.TypeString, nilOption),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.Operator("unknown"))),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpGreater)),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpBetween)),
		lite.DeclareIdent("active", lite.TypeBool, lite.WithOperators(lite.OpHas)),
		lite.DeclareIdent("active", lite.TypeBool, lite.WithOperators(lite.OpLess)),
		lite.DeclareIdent("age", lite.TypeInt64, lite.WithOperators(lite.OpHas)),
		lite.DeclareIdent("age", lite.TypeInt64, lite.WithOperators(lite.OpHasPrefix)),
		lite.DeclareIdent("created", lite.TypeDateTime, lite.WithOperators(lite.OpHasSuffix)),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(), lite.WithOperators(lite.OpEqual)),
	} {
		if _, err := lite.NewDeclarations(option); err == nil {
			t.Fatal("accepted invalid field operation configuration")
		}
	}
	for _, options := range [][]lite.IdentOption{
		{lite.WithOperators(lite.OpHasPrefix, lite.OpHasPrefix)},
		{lite.WithOperators(lite.OpHasPrefix)},
	} {
		declarations, err := lite.NewDeclarations(lite.DeclareIdent("name", lite.TypeString, options...))
		if err != nil {
			t.Fatal(err)
		}
		filter, err := lite.ParseFilterString(`name : "ali"`, declarations)
		if err != nil || filter.Conditions()[0].Operator != lite.OpHasPrefix {
			t.Fatalf("field option order or duplicate operations changed semantics: %v", err)
		}
	}
}

func TestOperatorOptionCopyAndReuse(t *testing.T) {
	operators := []lite.Operator{lite.OpEqual}
	operationOption := lite.WithOperators(operators...)
	operators[0] = lite.OpHas
	options := []lite.IdentOption{operationOption}
	declaration := lite.DeclareIdent("name", lite.TypeString, options...)
	options[0] = lite.WithOperators(lite.OpHas)
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			declarations, err := lite.NewDeclarations(declaration)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := lite.ParseFilterString(`name = "alice"`, declarations); err != nil {
				t.Fatal(err)
			}
			if _, err := lite.ParseFilterString(`name : "ali"`, declarations); err == nil {
				t.Fatal("caller mutation changed field allowlist")
			}
		})
	}
}

func TestBetweenOperatorIsIndependent(t *testing.T) {
	declarations, err := lite.NewDeclarations(lite.DeclareInt64Ident("age",
		lite.WithOperators(lite.OpBetween)))
	if err != nil {
		t.Fatal(err)
	}
	filter, err := lite.ParseFilterString(`between(age, 18, 60)`, declarations)
	if err != nil {
		t.Fatal(err)
	}
	conditions := filter.Conditions()
	if len(conditions) != 2 || conditions[0].Operator != lite.OpGreaterEqual || conditions[1].Operator != lite.OpLessEqual {
		t.Fatal("between did not expand to boundaries")
	}
	_, err = lite.ParseFilterString(`age >= 18 AND age <= 60`, declarations)
	var detail *lite.Error
	if !errors.As(err, &detail) || detail.Kind != lite.KindOperator || detail.Offset != 4 || detail.Field != "age" {
		t.Fatalf("boundary comparison bypassed allowlist: %v", err)
	}
}
