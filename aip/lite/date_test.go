package lite_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/flightzw/golego/aip/lite"
)

func TestDateValue(t *testing.T) {
	for _, input := range []string{"0001-01-01", "2024-02-29", "2026-12-08", "9999-12-31"} {
		date, err := lite.ParseDate(input)
		if err != nil {
			t.Fatal(err)
		}
		value, err := date.Value()
		if err != nil || value != input || date.String() != input {
			t.Fatalf("date %q: string=%q SQL value=%v error=%v", input, date.String(), value, err)
		}
	}
	for _, input := range []string{
		"0000-01-01", "10000-01-01", "2023-02-29", "2024-04-31", "2024-00-01", "2024-01-00",
		"2024-1-01", "2024-01-1", " 2024-01-01", "2024-01-01 ", "2024/01/01", "",
		"2024-01-01+08:00", "2024-01-01Z", "2024-01-01junk", "2024-01-01T25:00:00Z",
		"2024-01-01 12:60:00", "2024-02-30T10:00:00Z", "2024-01-01T00:00:60Z",
	} {
		if _, err := lite.ParseDate(input); err == nil {
			t.Fatal("accepted invalid calendar date:", input)
		}
	}
	var zero lite.Date
	if _, err := zero.Value(); err == nil || zero.String() != "" {
		t.Fatal("zero Date accepted as a database value")
	}
}

func TestDateTruncatesDateTime(t *testing.T) {
	for _, input := range []string{
		"2026-12-08T00:00:00Z", "2026-12-08 23:59:59", "2026-12-08 12:30:00.123456789",
		"2026-12-08T00:30:00+14:00", "2026-12-08T23:30:00-12:00", "2026-12-08T12:30:00.123456789+08:00",
	} {
		date, err := lite.ParseDate(input)
		if err != nil {
			t.Fatal(err)
		}
		value, err := date.Value()
		if err != nil || value != "2026-12-08" || date.String() != "2026-12-08" {
			t.Fatalf("datetime %q changed calendar date: value=%v date=%s err=%v", input, value, date, err)
		}
	}
}

func TestDateAndDateTimeCompatibility(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	for _, tc := range []struct {
		name     string
		options  []lite.DeclarationOption
		midnight time.Time
	}{
		{"RFC3339 default", nil, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)},
		{"DateTime layout", []lite.DeclarationOption{lite.WithTimeLayout(time.DateTime, location)}, time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			declarations, err := lite.NewDeclarations(append([]lite.DeclarationOption{
				lite.DeclareIdent("birthday", lite.TypeDate),
				lite.DeclareIdent("created", lite.TypeDateTime),
				lite.DeclareIdent("text", lite.TypeString),
			}, tc.options...)...)
			if err != nil {
				t.Fatal(err)
			}
			filter, err := lite.ParseFilterString(`birthday = "2026-12-08" AND created = "2026-12-08" AND text = "2026-12-08"`, declarations)
			if err != nil {
				t.Fatal(err)
			}
			conditions := filter.Conditions()
			date, ok := conditions[0].Values[0].(lite.Date)
			if !ok || date.String() != "2026-12-08" || conditions[0].Type != lite.TypeDate {
				t.Fatalf("calendar date was converted to a timestamp: %v", conditions[0])
			}
			if value, ok := conditions[1].Values[0].(time.Time); !ok || value != tc.midnight {
				t.Fatalf("date not interpreted at timestamp field midnight: %v", value)
			}
			if conditions[2].Values[0] != "2026-12-08" {
				t.Fatal("string field was automatically converted to a date")
			}
			for _, input := range []string{
				`created >= "2026-12-08" AND created < "2026-12-09"`,
				`in(created, "2026-12-08", "2026-12-09")`,
				`between(created, "2026-12-08", "2026-12-09")`,
			} {
				if _, err := lite.ParseFilterString(input, declarations); err != nil {
					t.Fatalf("timestamp field rejected date literal: %s: %v", input, err)
				}
			}
			for _, input := range []string{
				`birthday = "2026-12-08T00:00:00Z"`,
				`birthday >= "2026-12-08 00:00:00"`,
				`in(birthday, "2026-12-08", "2026-12-09T00:00:00Z")`,
				`between(birthday, "2026-12-08", "2026-12-09 00:00:00")`,
			} {
				filter, err := lite.ParseFilterString(input, declarations)
				if err != nil {
					t.Fatalf("date field rejected datetime coercion: %s: %v", input, err)
				}
				for _, condition := range filter.Conditions() {
					for _, value := range condition.Values {
						if _, ok := value.(lite.Date); !ok {
							t.Fatalf("date coercion left non-date value: %T", value)
						}
					}
				}
			}
			for _, input := range []string{
				`birthday = "2026-12-08T25:00:00Z"`,
				`birthday = "2026-12-08junk"`,
				`in(birthday, "2026-12-08", "2026-02-30 12:00:00")`,
				`between(birthday, "2026-12-08", "invalid")`,
			} {
				filter, err := lite.ParseFilterString(input, declarations)
				var detail *lite.Error
				if !errors.As(err, &detail) || detail.Kind != lite.KindType || len(filter.Conditions()) != 0 {
					t.Fatalf("invalid datetime coercion: input=%s filter=%v error=%v", input, filter, err)
				}
			}
		})
	}
}

func TestCalendarDateIntervals(t *testing.T) {
	declarations, err := lite.NewDeclarations(lite.DeclareIdent("date", lite.TypeDate))
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		`date >= "0001-01-01" AND date <= "9999-12-31"`,
		`date >= "2023-12-31" AND date < "2024-01-01"`,
		`between(date, "2024-02-29", "2024-03-01")`,
		`between(date, "2024-02-29", "2024-02-29")`,
		`between(date, "2024-03-01T23:59:59Z", "2024-03-01T00:00:00Z")`,
	} {
		if _, err := lite.ParseFilterString(input, declarations); err != nil {
			t.Fatal(err)
		}
	}
	for _, input := range []string{
		`between(date, "2024-03-01", "2024-02-29")`,
		`date > "2024-02-29" AND date <= "2024-02-29"`,
		`date >= "2024-01-01" AND date < "2023-12-31"`,
		`date > "2024-02-29 01:00:00" AND date <= "2024-02-29 23:00:00"`,
	} {
		_, err := lite.ParseFilterString(input, declarations)
		var detail *lite.Error
		if !errors.As(err, &detail) || detail.Kind != lite.KindRange {
			t.Fatalf("invalid date interval accepted: %s: %v", input, err)
		}
	}
	for _, option := range []lite.DeclarationOption{
		lite.WithTimeLayout(time.DateTime, time.UTC),
		lite.WithTimeLayout(time.DateOnly, time.UTC),
	} {
		configured, err := lite.NewDeclarations(lite.DeclareIdent("date", lite.TypeDate), option)
		if err != nil {
			t.Fatal(err)
		}
		filter, err := lite.ParseFilterString(`date = "2024-02-29T00:30:00+14:00"`, configured)
		if err != nil || filter.Conditions()[0].Values[0].(lite.Date).String() != "2024-02-29" {
			t.Fatalf("global date/time layout affected TypeDate conversion: %v", err)
		}
	}
}

func ExampleDate() {
	date, err := lite.ParseDate("2024-02-29")
	if err != nil {
		panic(err)
	}
	fmt.Println(date)
	// Output: 2024-02-29
}
