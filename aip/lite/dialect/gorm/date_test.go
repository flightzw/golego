package litegorm_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/flightzw/golego/aip/lite"
	litegorm "github.com/flightzw/golego/aip/lite/dialect/gorm"
)

func TestDateAndDateTimeQueries(t *testing.T) {
	type person struct {
		ID        int64
		Birthday  string `gorm:"type:date"`
		CreatedAt time.Time
	}
	db := openDB(t)
	if err := db.AutoMigrate(&person{}); err != nil {
		t.Fatal(err)
	}
	people := []person{
		{1, "2024-02-28", time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)},
		{2, "2024-02-29", time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)},
		{3, "2024-03-01", time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)},
	}
	if err := db.Create(&people).Error; err != nil {
		t.Fatal(err)
	}
	declarations, err := lite.NewDeclarations(
		lite.DeclareIdent("birthday", lite.TypeDate),
		lite.DeclareIdent("created_at", lite.TypeDateTime),
		lite.WithTimeLayout(time.DateTime, time.FixedZone("UTC+8", 8*60*60)),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		ids   []int64
	}{
		{`birthday = "2024-02-29"`, []int64{2}},
		{`birthday = "2024-02-29T00:30:00+14:00"`, []int64{2}},
		{`birthday = "2024-02-29T23:30:00-12:00"`, []int64{2}},
		{`birthday != "2024-02-29 12:30:00"`, []int64{1, 3}},
		{`birthday != "2024-02-29"`, []int64{1, 3}},
		{`birthday < "2024-02-29"`, []int64{1}},
		{`birthday >= "2024-02-29"`, []int64{2, 3}},
		{`birthday >= "2024-02-28" AND birthday < "2024-03-01"`, []int64{1, 2}},
		{`between(birthday, "2024-02-28", "2024-03-01")`, []int64{1, 2, 3}},
		{`in(birthday, "2024-02-29", "2024-03-01")`, []int64{2, 3}},
		{`birthday >= "2024-02-28T23:59:59Z" AND birthday < "2024-03-01 12:00:00"`, []int64{1, 2}},
		{`between(birthday, "2024-02-28 23:59:59", "2024-03-01T00:00:00Z")`, []int64{1, 2, 3}},
		{`in(birthday, "2024-02-29T12:30:00+08:00", "2024-03-01 23:59:59")`, []int64{2, 3}},
		{`in(birthday, "2024-02-29 12:30:00", "2024-02-29T00:00:00Z")`, []int64{2}},
		{`created_at = "2026-12-08"`, []int64{1}},
		{`created_at >= "2026-12-08" AND created_at < "2026-12-09"`, []int64{1, 2}},
		{`in(created_at, "2026-12-08", "2026-12-09")`, []int64{1, 3}},
		{`between(created_at, "2026-12-08", "2026-12-08 08:00:00")`, []int64{1, 2}},
		{`birthday = "2024-02-29" AND created_at = "2026-12-08 08:00:00"`, []int64{2}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			filter := parse(t, declarations, tc.input)
			var ids []int64
			if err := db.Model(&person{}).Scopes(litegorm.ApplyFilter(filter)).Order("id").Pluck("id", &ids).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(ids, tc.ids) {
				t.Fatalf("ids=%v, want %v", ids, tc.ids)
			}
		})
	}
}
