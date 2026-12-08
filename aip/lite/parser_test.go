package lite_test

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/flightzw/golego/aip/lite"
)

func fieldOptions() []lite.DeclarationOption {
	return []lite.DeclarationOption{
		lite.DeclareIdent("name", lite.TypeString), lite.DeclareIdent("user.name", lite.TypeString),
		lite.DeclareIdent("email", lite.TypeString), lite.DeclareIdent("age", lite.TypeInt64),
		lite.DeclareIdent("id", lite.TypeUint64), lite.DeclareIdent("score", lite.TypeFloat64),
		lite.DeclareIdent("active", lite.TypeBool), lite.DeclareIdent("created", lite.TypeDateTime),
		lite.DeclareIdent("birthday", lite.TypeDate),
	}
}

func parser(t *testing.T, opts ...lite.DeclarationOption) *lite.Declarations {
	t.Helper()
	p, err := lite.NewDeclarations(append(fieldOptions(), opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseValid(t *testing.T) {
	p := parser(t)
	for _, input := range []string{
		"", " \t\n\r", `name = "alice"`, `name != "ali*"`, `name : "50%_!*"`,
		`age >= 18 AND age < 60`, `age < 60 AND age >= 18`, `age >= 18 AND age <= 18`,
		`age > 18 AND age < 19`, `age >= -9223372036854775808 AND age <= 9223372036854775807`,
		`id >= 18446744073709551614 AND id <= 18446744073709551615`, `score > -1.5e2 AND score < 1E3`,
		`active = true`, `active != false`, `in(active, true, false)`, `in(age, 1, 1, 2)`,
		`in(name, "ali*", "AND", "x,y(z)")`, `between(age, 18, 60) AND name : "al"`,
		`between(id, 18446744073709551614, 18446744073709551615)`, `between(score, -1.5, 2e1)`,
		`between(age, 18, 18)`, `user.name = "你好"`,
		`name = "quote\" slash\\ line\n tab\t \/ \u4f60 \ud83d\ude00"`,
		`created >= "2026-12-08T08:00:00+08:00" AND created <= "2026-12-08T00:00:00Z"`,
		`between(created, "2026-12-08T00:00:00Z", "2026-12-09T00:00:00Z")`,
	} {
		t.Run(input, func(t *testing.T) {
			if _, err := p.Parse(input); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestParseRejected(t *testing.T) {
	p := parser(t)
	for _, tc := range []struct {
		input string
		kind  lite.ErrorKind
	}{
		{`name = "a" OR age = 18`, lite.KindSyntax}, {`NOT active`, lite.KindSyntax},
		{`name = "a" age = 18`, lite.KindSyntax}, {`(age >= 18)`, lite.KindSyntax},
		{`age = 18 AND`, lite.KindSyntax}, {`age == 18`, lite.KindType},
		{`unknown = 1`, lite.KindField}, {`18 <= age`, lite.KindSyntax},
		{`age > "18"`, lite.KindType}, {`age = id`, lite.KindType}, {`active`, lite.KindSyntax},
		{`name > "a"`, lite.KindType}, {`active : "true"`, lite.KindType}, {`active > false`, lite.KindType},
		{`age = 9223372036854775808`, lite.KindType}, {`age = 1.0`, lite.KindType},
		{`age = 1e1`, lite.KindType}, {`id = -1`, lite.KindType}, {`id = -0`, lite.KindType},
		{`id = 18446744073709551616`, lite.KindType}, {`score = 1e9999`, lite.KindType},
		{`age = 01`, lite.KindSyntax}, {`age = 18AND active = true`, lite.KindSyntax},
		{`age = +1`, lite.KindSyntax}, {`score = NaN`, lite.KindType}, {`name = null`, lite.KindType},
		{`name = "a\*"`, lite.KindSyntax}, {`name = "\uD800"`, lite.KindSyntax},
		{`name = "\uDC00"`, lite.KindSyntax}, {`name = "\uD800\u0041"`, lite.KindSyntax},
		{`name = "unfinished`, lite.KindSyntax}, {"name = \"a\nb\"", lite.KindSyntax},
		{"name = \"\xff\"", lite.KindSyntax}, {`name = "a";`, lite.KindSyntax},
		{`age = 18 AND age >= 10`, lite.KindConflict}, {`age >= 10 AND age = 18`, lite.KindConflict},
		{`age = 18 AND age = 18`, lite.KindConflict}, {`age > 10 AND age >= 18`, lite.KindConflict},
		{`age < 60 AND age <= 50`, lite.KindConflict}, {`name : "a" AND name = "a"`, lite.KindConflict},
		{`in(age, 1) AND age > 0`, lite.KindConflict}, {`age > 0 AND in(age, 1)`, lite.KindConflict},
		{`in(age, 1) AND in(age, 2)`, lite.KindConflict},
		{`age >= 60 AND age < 18`, lite.KindRange}, {`age > 18 AND age <= 18`, lite.KindRange},
		{`age >= 18 AND age < 18`, lite.KindRange}, {`age > 18 AND age < 18`, lite.KindRange},
		{`age < 18 AND age >= 60`, lite.KindRange},
		{`created > "2026-12-08T08:00:00+08:00" AND created <= "2026-12-08T00:00:00Z"`, lite.KindRange},
		{`in(age)`, lite.KindSyntax}, {`in(age, 1,)`, lite.KindType}, {`in(age, 1, "2")`, lite.KindType},
		{`in(age, id)`, lite.KindType}, {`in(age, in(id, 1))`, lite.KindType},
		{`age IN (1, 2)`, lite.KindSyntax}, {`other(age, 1)`, lite.KindField},
		{`between(age, 18)`, lite.KindSyntax}, {`between(age, 18, 60, 80)`, lite.KindSyntax},
		{`between(name, "a", "z")`, lite.KindType}, {`between(active, false, true)`, lite.KindType},
		{`between(age, 60, 18)`, lite.KindRange}, {`between(age, 18, 60) AND age > 20`, lite.KindConflict},
		{`age > 20 AND between(age, 18, 60)`, lite.KindConflict},
		{`between(age, 18, 60) AND between(age, 20, 50)`, lite.KindConflict},
		{`created = "2026-12-08 12:00:00"`, lite.KindType},
	} {
		t.Run(tc.input, func(t *testing.T) {
			filter, err := p.Parse(tc.input)
			var detail *lite.Error
			if !errors.Is(err, lite.ErrInvalidFilter) || !errors.As(err, &detail) || detail.Kind != tc.kind {
				t.Fatalf("error = %v, want kind %s", err, tc.kind)
			}
			if detail.Offset < 0 || detail.Offset > len(tc.input) {
				t.Fatalf("invalid byte offset: %d", detail.Offset)
			}
			if len(filter.Conditions()) != 0 {
				t.Fatal("error returned partial conditions")
			}
		})
	}
}

func TestBetweenExpansionAndErrorOffsets(t *testing.T) {
	p := parser(t)
	left, err := p.Parse(`between(age, 18, 60)`)
	if err != nil {
		t.Fatal(err)
	}
	right, err := p.Parse(`age >= 18 AND age <= 60`)
	if err != nil || !reflect.DeepEqual(left.Conditions(), right.Conditions()) {
		t.Fatalf("between expansion differs: %v", err)
	}
	for _, tc := range []struct {
		input string
		pos   int
	}{
		{`age = 1 AND age = 2`, 12},
		{`age > 2 AND age < 1`, 12},
		{`between(age, 60, 18)`, 17},
	} {
		_, err := p.Parse(tc.input)
		var detail *lite.Error
		if !errors.As(err, &detail) || detail.Offset != tc.pos || detail.Field != "age" {
			t.Fatalf("%s: error = %#v, want offset %d", tc.input, err, tc.pos)
		}
	}
}

func TestTimeAndMatchConfiguration(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	p, err := lite.NewDeclarations(
		lite.DeclareIdent("created", lite.TypeDateTime),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix)),
		lite.DeclareIdent("email", lite.TypeString, lite.WithOperators(lite.OpHasSuffix)),
		lite.WithTimeLayout(time.DateTime, location),
	)
	if err != nil {
		t.Fatal(err)
	}
	filter, err := p.Parse(`between(created, "2026-12-08 12:30:00", "2026-12-09 12:30:00") AND name : "al*" AND email : "example.com"`)
	if err != nil {
		t.Fatal(err)
	}
	conditions := filter.Conditions()
	want := time.Date(2026, 12, 8, 4, 30, 0, 0, time.UTC)
	if got := conditions[0].Values[0].(time.Time); got != want {
		t.Fatalf("timestamp = %v, want %v", got, want)
	}
	if conditions[2].Operator != lite.OpHasPrefix || conditions[3].Operator != lite.OpHasSuffix {
		t.Fatal("field match modes lost")
	}
	if _, err := p.Parse(`created = "2026-12-08T12:30:00Z"`); err == nil {
		t.Fatal("custom layout fell back to RFC3339")
	}
	filter, err = p.Parse(`in(created, "2026-12-08 12:30:00", "2026-12-09 12:30:00")`)
	if err != nil || filter.Conditions()[0].Values[0] != want {
		t.Fatalf("time rule not applied to in: %v", err)
	}
}

func TestTimeLayoutsAndPrecision(t *testing.T) {
	for _, tc := range []struct {
		layout, input string
		location      *time.Location
		want          time.Time
	}{
		{time.DateOnly, `created = "2026-12-08"`, time.FixedZone("UTC+8", 8*60*60), time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)},
		{time.DateTime, `created = "2026-12-08 12:30:00.123456789"`, time.UTC, time.Date(2026, 12, 8, 12, 30, 0, 123456789, time.UTC)},
		{time.RFC3339, `created = "2026-12-08T12:30:00-03:00"`, time.FixedZone("UTC+8", 8*60*60), time.Date(2026, 12, 8, 15, 30, 0, 0, time.UTC)},
	} {
		p := parser(t, lite.WithTimeLayout(tc.layout, tc.location))
		filter, err := p.Parse(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if got := filter.Conditions()[0].Values[0]; got != tc.want {
			t.Fatalf("%s: value=%v, want %v", tc.input, got, tc.want)
		}
	}
}

func ExampleDeclarations_Parse() {
	p, err := lite.NewDeclarations(
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix)),
		lite.DeclareIdent("age", lite.TypeInt64),
	)
	if err != nil {
		panic(err)
	}
	filter, err := p.Parse(`name : "ali" AND between(age, 18, 60)`)
	if err != nil {
		panic(err)
	}
	for _, condition := range filter.Conditions() {
		fmt.Println(condition.Field, condition.Operator, condition.Values)
	}
	// Output:
	// name :prefix [ali]
	// age >= [18]
	// age <= [60]
}

func TestImmutableAndConcurrent(t *testing.T) {
	options := fieldOptions()
	p, err := lite.NewDeclarations(options...)
	if err != nil {
		t.Fatal(err)
	}
	options[3] = lite.DeclareIdent("age", lite.TypeString)
	filter, err := p.Parse(`age = 18`)
	if err != nil {
		t.Fatal("caller option changes affected parser:", err)
	}
	conditions := filter.Conditions()
	conditions[0].Field = "other"
	conditions[0].Values[0] = "changed"
	if filter.Conditions()[0].Field != "age" || filter.Conditions()[0].Values[0] != int64(18) {
		t.Fatal("filter was mutated through snapshot")
	}
	for i := range 16 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			if _, err := p.Parse(`between(age, 18, 60) AND in(name, "a", "b")`); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLimits(t *testing.T) {
	for _, tc := range []struct {
		limits lite.Limits
		input  string
	}{
		{lite.Limits{MaxInputBytes: 5, MaxConditions: 10, MaxInValues: 10, MaxValues: 10}, `age = 18`},
		{lite.Limits{MaxInputBytes: 100, MaxConditions: 1, MaxInValues: 10, MaxValues: 10}, `between(age, 18, 60)`},
		{lite.Limits{MaxInputBytes: 100, MaxConditions: 10, MaxInValues: 1, MaxValues: 10}, `in(age, 1, 1)`},
		{lite.Limits{MaxInputBytes: 100, MaxConditions: 10, MaxInValues: 10, MaxValues: 1}, `between(age, 18, 60)`},
		{lite.Limits{MaxInputBytes: 100, MaxConditions: 10, MaxInValues: 10, MaxValues: 2}, `in(age, 1, 2) AND active = true`},
	} {
		p := parser(t, lite.WithLimits(tc.limits))
		filter, err := p.Parse(tc.input)
		var detail *lite.Error
		if !errors.As(err, &detail) || detail.Kind != lite.KindLimit || len(filter.Conditions()) > 0 {
			t.Fatalf("%s: filter/error = %v/%v", tc.input, filter, err)
		}
	}
	// Bounds are inclusive: a between using exactly two conditions and values is accepted.
	p := parser(t, lite.WithLimits(lite.Limits{MaxInputBytes: 100, MaxConditions: 2, MaxInValues: 1, MaxValues: 2}))
	if _, err := p.Parse(`between(age, 18, 60)`); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidConfiguration(t *testing.T) {
	for _, options := range [][]lite.DeclarationOption{
		{lite.DeclareIdent("a..b", lite.TypeString)}, {lite.DeclareIdent("AND", lite.TypeString)},
		{lite.DeclareIdent("", lite.TypeString)}, {lite.DeclareIdent("a", 0)}, {lite.DeclareIdent("a", 99)}, {nil},
		{lite.DeclareIdent("age", lite.TypeInt64)}, {lite.DeclareIdent("age", lite.TypeString)},
		{lite.WithLimits(lite.Limits{})},
		{lite.WithTimeLayout("", time.UTC)},
		{lite.WithTimeLayout(time.DateTime, nil)},
		{lite.WithTimeLayout(time.DateOnly, time.UTC), lite.WithTimeLayout(time.DateOnly, time.UTC)},
	} {
		if _, err := lite.NewDeclarations(append(fieldOptions(), options...)...); err == nil {
			t.Fatal("expected configuration error")
		}
	}
	for _, p := range []*lite.Declarations{nil, {}} {
		if _, err := p.Parse(""); err == nil {
			t.Fatal("uninitialized parser accepted input")
		}
	}
}

func TestFieldRegistrationOptions(t *testing.T) {
	options := []lite.IdentOption{lite.WithOperators(lite.OpHasPrefix)}
	name := lite.DeclareIdent("name", lite.TypeString, options...)
	options[0] = lite.WithOperators(lite.OpHasSuffix)
	created := lite.DeclareIdent("created", lite.TypeDateTime)
	layout := lite.WithTimeLayout(time.DateTime, time.UTC)
	for _, options := range [][]lite.DeclarationOption{
		{name, created, layout},
		{layout, created, name},
	} {
		p, err := lite.NewDeclarations(options...)
		if err != nil {
			t.Fatal(err)
		}
		filter, err := p.Parse(`name : "ali" AND created >= "2026-12-08 12:30:00"`)
		if err != nil {
			t.Fatal(err)
		}
		conditions := filter.Conditions()
		if conditions[0].Operator != lite.OpHasPrefix || conditions[1].Values[0] != time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC) {
			t.Fatal("configuration depends on registration order:", conditions)
		}
	}
	// Reusing a declaration preserves its mode but not another registry's time rule.
	plain, err := lite.NewDeclarations(name, created)
	if err != nil {
		t.Fatal(err)
	}
	filter, err := plain.Parse(`name : "ali" AND created = "2026-12-08T12:30:00Z"`)
	if err != nil || filter.Conditions()[0].Operator != lite.OpHasPrefix {
		t.Fatalf("field option retained another parser's configuration: %v", err)
	}
	for _, typ := range []lite.Type{lite.TypeString, lite.TypeInt64} {
		if _, err := lite.NewDeclarations(name, lite.DeclareIdent("name", typ)); err == nil || !strings.Contains(err.Error(), "duplicate field") {
			t.Fatalf("duplicate registration error = %v", err)
		}
	}
	empty, err := lite.NewDeclarations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.Parse(""); err != nil {
		t.Fatal(err)
	}
	_, err = empty.Parse(`name = "alice"`)
	var detail *lite.Error
	if !errors.As(err, &detail) || detail.Kind != lite.KindField {
		t.Fatalf("empty registry accepted field query: %v", err)
	}
}

func TestIdentHasOperators(t *testing.T) {
	for _, tc := range []struct {
		option lite.DeclarationOption
		op     lite.Operator
	}{
		{lite.DeclareIdent("name", lite.TypeString), lite.OpHas},
		{lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHas)), lite.OpHas},
		{lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix)), lite.OpHasPrefix},
		{lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasSuffix)), lite.OpHasSuffix},
	} {
		declarations, err := lite.NewDeclarations(tc.option)
		if err != nil {
			t.Fatal(err)
		}
		filter, err := declarations.Parse(`name : "ali"`)
		if err != nil {
			t.Fatal(err)
		}
		if filter.Conditions()[0].Operator != tc.op {
			t.Fatal("declared ':' operation lost")
		}
		for _, input := range []string{`name :prefix "ali"`, `name :suffix "ali"`} {
			if _, err := declarations.Parse(input); err == nil {
				t.Fatal("client selected a backend matching operation")
			}
		}
	}
	for _, option := range []lite.DeclarationOption{
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.Operator(":unknown"))),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix, lite.OpHasSuffix)),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHas, lite.OpHasPrefix)),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasSuffix, lite.OpHas)),
		lite.DeclareIdent("age", lite.TypeInt64, lite.WithOperators(lite.OpHasPrefix)),
		lite.DeclareIdent("active", lite.TypeBool, lite.WithOperators(lite.OpHas)),
		lite.DeclareIdent("created", lite.TypeDateTime, lite.WithOperators(lite.OpHasSuffix)),
	} {
		if _, err := lite.NewDeclarations(option); err == nil {
			t.Fatal("accepted invalid field match mode")
		}
	}
}

func TestNumericValues(t *testing.T) {
	filter, err := parser(t).Parse(`id = 18446744073709551615 AND age = -9223372036854775808 AND score = 1e2`)
	if err != nil {
		t.Fatal(err)
	}
	conditions := filter.Conditions()
	if conditions[0].Values[0] != uint64(math.MaxUint64) || conditions[1].Values[0] != int64(math.MinInt64) || conditions[2].Values[0] != float64(100) {
		t.Fatal("numeric precision lost:", conditions)
	}
}

func FuzzParse(f *testing.F) {
	for _, input := range []string{"", `between(age, 1, 5)`, `name : "a\\*"`, `in(age, 1, 2) AND age = 3`, `name = "\ud83d\ude00"`,
		`birthday = "2024-02-29"`, `birthday = "2024-02-29T00:30:00+14:00"`,
		`between(birthday, "2024-01-01", "2024-12-31")`, `created = "2024-02-29"`} {
		f.Add(input)
	}
	p, err := lite.NewDeclarations(fieldOptions()...)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, input string) {
		filter, err := p.Parse(input)
		if err != nil && len(filter.Conditions()) != 0 {
			t.Fatal("partial result after error")
		}
		if err == nil && strings.TrimSpace(input) != "" && len(filter.Conditions()) == 0 {
			t.Fatal("nonempty input produced no conditions")
		}
	})
}
