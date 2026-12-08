package lite_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/flightzw/golego/aip/lite"
)

func TestGlobalDateTimeLayout(t *testing.T) {
	location := time.FixedZone("UTC+8", 8*60*60)
	configuration := lite.WithTimeLayout(time.DateTime, location)
	fields := []lite.DeclarationOption{
		lite.DeclareIdent("start", lite.TypeDateTime),
		lite.DeclareIdent("end", lite.TypeDateTime),
		lite.DeclareIdent("selected", lite.TypeDateTime),
		lite.DeclareIdent("window", lite.TypeDateTime),
		lite.DeclareIdent("birthday", lite.TypeDate),
		lite.DeclareIdent("text", lite.TypeString),
	}
	for _, options := range [][]lite.DeclarationOption{
		append([]lite.DeclarationOption{configuration}, fields...),
		append(append([]lite.DeclarationOption(nil), fields...), configuration),
	} {
		declarations, err := lite.NewDeclarations(options...)
		if err != nil {
			t.Fatal(err)
		}
		filter, err := lite.ParseFilterString(
			`start >= "2026-12-08 12:30:00" AND end < "2026-12-09" AND `+
				`in(selected, "2026-12-08 08:00:00", "2026-12-08") AND `+
				`between(window, "2026-12-08", "2026-12-08 12:30:00") AND `+
				`birthday = "2026-12-08T00:30:00+14:00" AND text = "2026-12-08 12:30:00"`, declarations)
		if err != nil {
			t.Fatal(err)
		}
		conditions := filter.Conditions()
		want := []time.Time{
			time.Date(2026, 12, 8, 4, 30, 0, 0, time.UTC),
			time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 8, 4, 30, 0, 0, time.UTC),
		}
		for i, value := range want {
			if conditions[i].Type != lite.TypeDateTime || conditions[i].Values[0] != value {
				t.Fatalf("condition %d does not use the global layout/location: %v", i, conditions[i])
			}
		}
		if conditions[2].Values[1] != want[3] {
			t.Fatal("global layout not applied to all in candidates")
		}
		if conditions[5].Values[0].(lite.Date).String() != "2026-12-08" || conditions[6].Values[0] != "2026-12-08 12:30:00" {
			t.Fatal("global configuration changed Date or String conversion")
		}
		if _, err := lite.ParseFilterString(`end = "2026-12-08T12:30:00Z"`, declarations); err == nil {
			t.Fatal("custom global layout fell back to RFC3339")
		}
		if _, err := lite.ParseFilterString(`end = 1700000000`, declarations); err == nil {
			t.Fatal("DateTime accepted a numeric Unix timestamp")
		}
	}
	// Reusing field declarations must not retain another declaration set's layout.
	defaults, err := lite.NewDeclarations(fields...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lite.ParseFilterString(`end = "2026-12-08T12:30:00Z"`, defaults); err != nil {
		t.Fatal(err)
	}
	if _, err := lite.ParseFilterString(`end = "2026-12-08 12:30:00"`, defaults); err == nil {
		t.Fatal("global configuration leaked between declaration sets")
	}
}

func TestGlobalDateTimeConfigurationReuse(t *testing.T) {
	configuration := lite.WithTimeLayout(time.DateTime, time.UTC)
	field := lite.DeclareIdent("created", lite.TypeDateTime)
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			declarations, err := lite.NewDeclarations(configuration, field)
			if err != nil {
				t.Fatal(err)
			}
			filter, err := lite.ParseFilterString(`created = "2026-12-08 12:30:00"`, declarations)
			if err != nil || filter.Conditions()[0].Values[0] != time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC) {
				t.Fatalf("reused global configuration: %v", err)
			}
		})
	}
	// Global time configuration does not require any date/time field.
	if declarations, err := lite.NewDeclarations(configuration); err != nil {
		t.Fatal(err)
	} else if _, err := declarations.Parse(""); err != nil {
		t.Fatal(err)
	}
}
