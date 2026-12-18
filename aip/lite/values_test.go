package lite_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/flightzw/golego/aip/lite"
)

type accountStatus int32

const (
	accountStatusWaitActivation accountStatus = 0
	accountStatusNormal         accountStatus = 1
	accountStatusDisabled       accountStatus = 2
)

type httpMethod string

const (
	httpMethodGet  httpMethod = "GET"
	httpMethodPost httpMethod = "POST"
)

type roleLevel uint32

const (
	roleLevelGuest roleLevel = 1
	roleLevelAdmin roleLevel = 10
)

func TestFieldAllowedValues(t *testing.T) {
	declarations, err := lite.NewDeclarations(
		lite.DeclareIdent("status", lite.TypeInt64,
			lite.WithIntValues(accountStatusWaitActivation, accountStatusNormal, accountStatusDisabled),
		),
		lite.DeclareStringIdent("method",
			lite.WithStringValues(httpMethodGet, httpMethodPost),
		),
		lite.DeclareUint64Ident("level",
			lite.WithUintValues(roleLevelGuest, roleLevelAdmin),
		),
		lite.DeclareInt64Ident("signed",
			lite.WithValues(int64(-1), int64(0), int64(1), int64(1)),
		),
		lite.DeclareStringIdent("scope",
			lite.WithValues("read", "write", ""),
		),
		lite.DeclareUint64Ident("big",
			lite.WithValues(uint64(18446744073709551615)),
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, input := range []string{
		`status = 0`,
		`status != 2`,
		`in(status, 0, 1, 2)`,
		`method = "GET"`,
		`method != "POST"`,
		`in(method, "GET", "POST")`,
		`level = 1`,
		`level != 10`,
		`in(level, 1, 10)`,
		`signed = -1`,
		`signed = 0`,
		`scope = ""`,
		`big = 18446744073709551615`,
	} {
		if _, err := lite.ParseFilterString(input, declarations); err != nil {
			t.Fatalf("allowed value %s rejected: %v", input, err)
		}
	}

	for _, tc := range []struct {
		input  string
		kind   lite.ErrorKind
		field  string
		offset int
	}{
		{`status = 99`, lite.KindValue, "status", 9},
		{`status != -1`, lite.KindValue, "status", 10},
		{`in(status, 1, 99)`, lite.KindValue, "status", 14},
		{`method = "DELETE"`, lite.KindValue, "method", 9},
		{`in(method, "GET", "PUT")`, lite.KindValue, "method", 18},
		{`level = 2`, lite.KindValue, "level", 8},
		{`status = "1"`, lite.KindType, "status", 9},
		{`method = 1`, lite.KindType, "method", 9},
		{`status > 1`, lite.KindOperator, "status", 7},
		{`status >= 1`, lite.KindOperator, "status", 7},
		{`status < 2`, lite.KindOperator, "status", 7},
		{`status <= 2`, lite.KindOperator, "status", 7},
		{`between(status, 0, 2)`, lite.KindOperator, "status", 0},
		{`level > 1`, lite.KindOperator, "level", 6},
		{`between(level, 1, 10)`, lite.KindOperator, "level", 0},
		{`method : "G"`, lite.KindOperator, "method", 7},
	} {
		t.Run(tc.input, func(t *testing.T) {
			filter, err := lite.ParseFilterString(tc.input, declarations)
			var detail *lite.Error
			if !errors.Is(err, lite.ErrInvalidFilter) || !errors.As(err, &detail) || detail.Kind != tc.kind {
				t.Fatalf("error = %v, want kind %s", err, tc.kind)
			}
			if detail.Field != tc.field || detail.Offset != tc.offset {
				t.Fatalf("detail = (%q, %d), want (%q, %d)", detail.Field, detail.Offset, tc.field, tc.offset)
			}
			if len(filter.Conditions()) != 0 {
				t.Fatal("rejected filter returned partial conditions")
			}
		})
	}
}

func TestAllowedValuesWithOperatorOverrides(t *testing.T) {
	declarations, err := lite.NewDeclarations(
		lite.DeclareIdent("status", lite.TypeInt64,
			lite.WithOperators(lite.OpEqual, lite.OpNotEqual),
			lite.WithIntValues(accountStatusWaitActivation, accountStatusNormal),
		),
		lite.DeclareStringIdent("method",
			lite.WithStringValues(httpMethodGet, httpMethodPost),
			lite.WithOperators(lite.OpIn),
		),
		lite.DeclareInt64Ident("closed",
			lite.WithValues(int64(1)),
			lite.WithOperators(),
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, input := range []string{
		`status = 0`,
		`status != 1`,
		`in(method, "GET", "POST")`,
	} {
		if _, err := lite.ParseFilterString(input, declarations); err != nil {
			t.Fatalf("allowed query %s rejected: %v", input, err)
		}
	}

	for _, tc := range []struct {
		input string
		kind  lite.ErrorKind
	}{
		{`in(status, 0, 1)`, lite.KindOperator},
		{`status = 2`, lite.KindValue},
		{`method = "GET"`, lite.KindOperator},
		{`in(method, "DELETE")`, lite.KindValue},
		{`closed = 1`, lite.KindOperator},
	} {
		_, err := lite.ParseFilterString(tc.input, declarations)
		var detail *lite.Error
		if !errors.As(err, &detail) || detail.Kind != tc.kind {
			t.Fatalf("%s: error = %v, want kind %s", tc.input, err, tc.kind)
		}
	}
}

func TestAllowedValuesConfigurationValidation(t *testing.T) {
	for i, option := range []lite.DeclarationOption{
		// Empty values
		lite.DeclareInt64Ident("status", lite.WithValues()),
		lite.DeclareInt64Ident("status", lite.WithIntValues[accountStatus]()),
		lite.DeclareStringIdent("method", lite.WithStringValues[httpMethod]()),
		lite.DeclareUint64Ident("level", lite.WithUintValues[roleLevel]()),
		// Duplicate configuration
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1)), lite.WithValues(int64(2))),
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1)), lite.WithIntValues(accountStatusNormal)),
		lite.DeclareStringIdent("method", lite.WithStringValues(httpMethodGet), lite.WithValues("POST")),
		// Unsupported field types
		lite.DeclareFloat64Ident("score", lite.WithValues(1.5)),
		lite.DeclareBoolIdent("active", lite.WithValues(true)),
		lite.DeclareDateTimeIdent("created", lite.WithValues("2026-12-08T00:00:00Z")),
		lite.DeclareDateIdent("birthday", lite.WithValues("2026-12-08")),
		// Value type mismatches
		lite.DeclareInt64Ident("status", lite.WithValues("1")),
		lite.DeclareInt64Ident("status", lite.WithValues(1)),
		lite.DeclareInt64Ident("status", lite.WithValues(int32(1))),
		lite.DeclareInt64Ident("status", lite.WithValues(uint64(1))),
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1), nil)),
		lite.DeclareInt64Ident("status", lite.WithStringValues("1")),
		lite.DeclareUint64Ident("level", lite.WithValues(int64(1))),
		lite.DeclareUint64Ident("level", lite.WithIntValues(1)),
		lite.DeclareStringIdent("method", lite.WithValues(int64(1))),
		lite.DeclareStringIdent("method", lite.WithIntValues(accountStatusNormal)),
		lite.DeclareStringIdent("method", lite.WithValues(httpMethodGet)),
		// Non-discrete operators rejected with allowed values (regardless of option order)
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1)), lite.WithOperators(lite.OpGreater)),
		lite.DeclareInt64Ident("status", lite.WithOperators(lite.OpGreaterEqual), lite.WithValues(int64(1))),
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1)), lite.WithOperators(lite.OpLess)),
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1)), lite.WithOperators(lite.OpLessEqual)),
		lite.DeclareInt64Ident("status", lite.WithValues(int64(1)), lite.WithOperators(lite.OpBetween)),
		lite.DeclareUint64Ident("level", lite.WithOperators(lite.OpBetween), lite.WithUintValues(roleLevelAdmin)),
		lite.DeclareStringIdent("method", lite.WithStringValues(httpMethodGet), lite.WithOperators(lite.OpHas)),
		lite.DeclareStringIdent("method", lite.WithOperators(lite.OpHasPrefix), lite.WithStringValues(httpMethodGet)),
		lite.DeclareStringIdent("method", lite.WithStringValues(httpMethodGet), lite.WithOperators(lite.OpHasSuffix)),
	} {
		if _, err := lite.NewDeclarations(option); err == nil {
			t.Fatalf("case %d: accepted invalid allowed-values configuration", i)
		}
	}
}

func TestAllowedValuesOptionCopyAndReuse(t *testing.T) {
	values := []any{int64(1)}
	valuesOption := lite.WithValues(values...)
	values[0] = int64(2)

	declaration := lite.DeclareInt64Ident("status", valuesOption)
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			declarations, err := lite.NewDeclarations(declaration)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := lite.ParseFilterString(`status = 1`, declarations); err != nil {
				t.Fatal(err)
			}
			if _, err := lite.ParseFilterString(`status = 2`, declarations); err == nil {
				t.Fatal("caller mutation changed allowed values")
			}
		})
	}
}
