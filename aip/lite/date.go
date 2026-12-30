package lite

import (
	"cmp"
	"database/sql/driver"
	"fmt"
	"time"
)

var _ driver.Valuer = Date{}

// Date is an immutable calendar date without time of day or timezone.
// Construct it with ParseDate. Its zero value is not a valid SQL parameter.
// GORM can bind it through driver.Valuer; it is not a database scan destination.
type Date struct {
	year  int
	month time.Month
	day   int
}

// ParseDate accepts YYYY-MM-DD, RFC3339 and time.DateTime (including fractional
// seconds). Date/time inputs are reduced to their original calendar date before
// any timezone conversion. The resulting year must be in 0001..9999.
func ParseDate(value string) (Date, error) {
	for _, layout := range []string{time.DateOnly, time.RFC3339Nano, time.DateTime} {
		date, err := parseDateLayout(value, layout)
		if err == nil {
			return date, nil
		}
	}
	return Date{}, fmt.Errorf("lite: expected YYYY-MM-DD, RFC3339 or DateTime with a year in 0001..9999")
}

// String returns YYYY-MM-DD, or an empty string for the zero value.
func (d Date) String() string {
	if d.year == 0 {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.year, d.month, d.day)
}

// Value binds a canonical date string, without timezone conversion.
func (d Date) Value() (driver.Value, error) {
	if d.year == 0 {
		return nil, fmt.Errorf("lite: invalid zero date")
	}
	return d.String(), nil
}

func (d Date) at(location *time.Location) time.Time {
	return time.Date(d.year, d.month, d.day, 0, 0, 0, 0, location)
}

func (d Date) compare(other Date) int {
	if order := cmp.Compare(d.year, other.year); order != 0 {
		return order
	}
	if order := cmp.Compare(d.month, other.month); order != 0 {
		return order
	}
	return cmp.Compare(d.day, other.day)
}

func parseDateLayout(value, layout string) (Date, error) {
	parsed, err := time.Parse(layout, value)
	if err != nil {
		return Date{}, err
	}
	if parsed.Year() < 1 || parsed.Year() > 9999 {
		return Date{}, fmt.Errorf("lite: date year must be between 0001 and 9999")
	}
	return Date{year: parsed.Year(), month: parsed.Month(), day: parsed.Day()}, nil
}

func parseDateTime(value string, rule timeRule) (time.Time, error) {
	// Date literals retain their calendar meaning even with a custom date/time
	// layout. Interpret them at midnight in the globally configured location.
	if date, err := parseDateLayout(value, time.DateOnly); err == nil {
		return date.at(rule.location).UTC(), nil
	}
	parsed, err := time.ParseInLocation(rule.layout, value, rule.location)
	return parsed.UTC(), err
}
