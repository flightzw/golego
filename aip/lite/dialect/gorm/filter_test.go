package litegorm_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/flightzw/golego/aip/lite"
	litegorm "github.com/flightzw/golego/aip/lite/dialect/gorm"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type user struct {
	ID      int64
	Name    string
	Age     int64
	Active  bool
	Created time.Time
}

func TestFilterQueryResults(t *testing.T) {
	db := openDB(t)
	p := newParser(t)
	mapping := litegorm.FieldMap{"prefix": "name", "suffix": "name"}
	for _, tc := range []struct {
		input string
		ids   []int64
	}{
		{"", []int64{1, 2, 3, 4, 5}},
		{`name = "ali*"`, []int64{5}},
		{`name != "alice"`, []int64{2, 3, 4, 5}},
		{`name : "ali"`, []int64{1, 2, 5}},
		{`prefix : "ali"`, []int64{1, 5}},
		{`prefix = "ali"`, []int64{}},
		{`in(prefix, "ali*")`, []int64{5}},
		{`suffix : "ice"`, []int64{1, 2, 3, 4}},
		{`name : "al%_!"`, []int64{3, 4}},
		{`prefix : "al%_!"`, []int64{3}},
		{`suffix : "%_!ice"`, []int64{3, 4}},
		{`name : "ali*"`, []int64{5}},
		{`name : ""`, []int64{1, 2, 3, 4, 5}},
		{`name = "' OR 1=1 --"`, []int64{}},
		{`in(name, "alice", "ali*")`, []int64{1, 5}},
		{`in(id, 1)`, []int64{1}},
		{`in(id, 1, 1, 3) AND active = true`, []int64{1, 3}},
		{`age >= 18 AND age < 60`, []int64{1, 2, 5}},
		{`between(age, 18, 60)`, []int64{1, 2, 3, 5}},
		{`between(age, 18, 18)`, []int64{1}},
		{`age > 18 AND age <= 40`, []int64{2, 5}},
		{`prefix : "al" AND suffix : "ice" AND active != false`, []int64{1, 3}},
		{`created >= "2026-12-08T00:00:00Z" AND created < "2026-12-09T00:00:00Z"`, []int64{1, 2}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var ids []int64
			result := db.Model(&user{}).Scopes(litegorm.ApplyFilter(parse(t, p, tc.input), litegorm.WithFilterFieldMap(mapping))).Order("id").Pluck("id", &ids)
			if result.Error != nil {
				t.Fatal(result.Error)
			}
			if !reflect.DeepEqual(ids, tc.ids) {
				t.Fatalf("ids = %v, want %v", ids, tc.ids)
			}
		})
	}
}

func TestTimeLayoutQuery(t *testing.T) {
	db := openDB(t)
	p := newParser(t, lite.WithTimeLayout(time.DateTime, time.FixedZone("UTC+8", 8*60*60)))
	filter := parse(t, p, `between(created, "2026-12-08 08:00:00", "2026-12-08 20:00:00")`)
	var ids []int64
	if err := db.Model(&user{}).Scopes(litegorm.ApplyFilter(filter)).Order("id").Pluck("id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []int64{1, 2}) {
		t.Fatalf("time ids = %v", ids)
	}
}

func TestRestrictedFieldQuery(t *testing.T) {
	db := openDB(t)
	declarations, err := lite.NewDeclarations(
		lite.DeclareIdent("age", lite.TypeInt64, lite.WithOperators(lite.OpBetween)),
		lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix)),
	)
	if err != nil {
		t.Fatal(err)
	}
	filter := parse(t, declarations, `between(age, 18, 60) AND name : "ali"`)
	var ids []int64
	if err := db.Model(&user{}).Scopes(litegorm.ApplyFilter(filter)).Order("id").Pluck("id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []int64{1, 5}) {
		t.Fatalf("restricted field query: %v", ids)
	}
}

func TestExistingOrConditionsAndMapping(t *testing.T) {
	db := openDB(t)
	p := newParser(t)
	fields := litegorm.FieldMap{"prefix": "users.name"}
	option := litegorm.WithFilterFieldMap(fields)
	fields["prefix"] = "unsafe SQL"
	filter := parse(t, p, `prefix : "ali" AND active = true`)
	var ids []int64
	if err := db.Model(&user{}).Where("id = ?", 1).Or("id = ?", 2).
		Scopes(litegorm.ApplyFilter(filter, option)).Pluck("id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []int64{1}) {
		t.Fatalf("existing OR grouping changed: %v", ids)
	}
	for _, path := range []string{"name; DROP TABLE users", "name AS other", "users.*", "a..name", ""} {
		var users []user
		err := db.Scopes(litegorm.ApplyFilter(filter, litegorm.WithFilterFieldMap(litegorm.FieldMap{"prefix": path}))).Find(&users).Error
		if !errors.Is(err, litegorm.ErrInvalidQuery) {
			t.Fatalf("path %q error = %v", path, err)
		}
		if len(users) != 0 {
			t.Fatal("executed invalid filter")
		}
	}
}

func TestOrderAndPagination(t *testing.T) {
	db := openDB(t)
	p := newParser(t, lite.WithSortableFields("id", "age", "public_age"))
	order, err := p.ParseOrderBy("age desc")
	if err != nil {
		t.Fatal(err)
	}
	filter := parse(t, p, `age >= 18`)
	var users []user
	total, err := litegorm.FindByPage(db.Model(&user{}), &users,
		lite.ListFilter(filter), lite.ListOrderBy(order), lite.ListOffset(1), lite.ListLimit(2))
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(users) != 2 || users[0].ID != 5 || users[1].ID != 2 {
		t.Fatalf("total=%d rows=%v", total, users)
	}
	// Callers create a fresh query chain for each paginated query, as in standard.
	base := func() *gorm.DB { return db.Model(&user{}).Where("active = ?", true) }
	var filtered []user
	if count, err := litegorm.FindByPage(base(), &filtered,
		lite.ListFilter(parse(t, p, `age >= 18`)), lite.ListLimit(1)); err != nil || count != 2 {
		t.Fatalf("filtered reusable base: total=%d err=%v", count, err)
	}
	for range 2 {
		var page []user
		count, err := litegorm.FindByPage(base(), &page, lite.ListLimit(1))
		if err != nil || count != 3 || len(page) != 1 || page[0].ID != 1 {
			t.Fatalf("reused base: total=%d rows=%v err=%v", count, page, err)
		}
	}
	var inferred []user
	if count, err := litegorm.FindByPage(db, &inferred, lite.ListOffset(-1), lite.ListLimit(0)); err != nil || count != 5 || len(inferred) != 5 {
		t.Fatalf("inferred model: %d %v %v", count, inferred, err)
	}
	var empty []user
	if count, err := litegorm.FindByPage(db, &empty, lite.ListFilter(filter), lite.ListOffset(100)); err != nil || count != 4 || len(empty) != 0 {
		t.Fatalf("empty page count: %d %v %v", count, empty, err)
	}
	var ids []int64
	publicOrder, err := p.ParseOrderBy("public_age desc")
	if err != nil {
		t.Fatal(err)
	}
	mapping := litegorm.FieldMap{"public_age": "age"}
	option := litegorm.WithOrderByFieldMap(mapping)
	mapping["public_age"] = "bad SQL"
	if err := db.Model(&user{}).Scopes(litegorm.ApplyOrderBy(publicOrder, option)).Pluck("id", &ids).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []int64{3, 5, 2, 1, 4}) {
		t.Fatalf("order mapping: %v", ids)
	}
	badOrder := lite.OrderBy{Fields: []lite.OrderField{{Path: "id; DROP TABLE users"}}}
	if err := db.Scopes(litegorm.ApplyOrderBy(badOrder)).Find(&users).Error; !errors.Is(err, litegorm.ErrInvalidQuery) {
		t.Fatalf("invalid order error: %v", err)
	}
}

func TestColumnAliasInQueriesAndFindByPage(t *testing.T) {
	db := openDB(t)
	declarations, err := lite.NewDeclarations(
		lite.DeclareStringIdent("question", lite.WithColumn("name")),
		lite.DeclareInt64Ident("years", lite.WithColumn("users.age")),
		lite.WithSortableFields("id", "question", "years"),
	)
	if err != nil {
		t.Fatal(err)
	}

	filter, err := declarations.Parse(`question : "ali" AND years >= 18`)
	if err != nil {
		t.Fatal(err)
	}
	order, err := declarations.ParseOrderBy("years desc")
	if err != nil {
		t.Fatal(err)
	}
	var rows []user
	total, err := litegorm.FindByPage(db.Model(&user{}), &rows,
		lite.ListFilter(filter), lite.ListOrderBy(order), lite.ListLimit(10))
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(rows) != 3 || rows[0].ID != 5 || rows[1].ID != 2 || rows[2].ID != 1 {
		t.Fatalf("FindByPage with WithColumn: total=%d rows=%v", total, rows)
	}

	// FieldMap overrides WithColumn when both are present.
	badOverride := litegorm.WithFilterFieldMap(litegorm.FieldMap{"question": "bad; SQL"})
	var ignored []user
	if err := db.Model(&user{}).Scopes(litegorm.ApplyFilter(filter, badOverride)).Find(&ignored).Error; !errors.Is(err, litegorm.ErrInvalidQuery) {
		t.Fatalf("FieldMap did not override WithColumn: %v", err)
	}

	// Manually constructed invalid OrderField.Column is still rejected by dialect.
	badColumnOrder := lite.OrderBy{Fields: []lite.OrderField{{Path: "question", Column: "name; DROP TABLE users"}}}
	if err := db.Model(&user{}).Scopes(litegorm.ApplyOrderBy(badColumnOrder)).Find(&ignored).Error; !errors.Is(err, litegorm.ErrInvalidQuery) {
		t.Fatalf("invalid OrderField.Column accepted: %v", err)
	}
}

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&user{}); err != nil {
		t.Fatal(err)
	}
	rows := []user{
		{ID: 1, Name: "alice", Age: 18, Active: true, Created: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)},
		{ID: 2, Name: "malice", Age: 30, Active: false, Created: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)},
		{ID: 3, Name: "al%_!ice", Age: 60, Active: true, Created: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)},
		{ID: 4, Name: "xal%_!ice", Age: 17, Active: true},
		{ID: 5, Name: "ali*", Age: 40, Active: false},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func newParser(t *testing.T, options ...lite.DeclarationOption) *lite.Declarations {
	t.Helper()
	p, err := lite.NewDeclarations(append([]lite.DeclarationOption{
		lite.DeclareIdent("id", lite.TypeInt64), lite.DeclareIdent("name", lite.TypeString),
		lite.DeclareIdent("prefix", lite.TypeString,
			lite.WithOperators(lite.OpDiscrete|lite.OpHasPrefix)),
		lite.DeclareIdent("suffix", lite.TypeString,
			lite.WithOperators(lite.OpDiscrete|lite.OpHasSuffix)),
		lite.DeclareIdent("age", lite.TypeInt64), lite.DeclareIdent("active", lite.TypeBool),
		lite.DeclareIdent("created", lite.TypeDateTime),
	}, options...)...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func parse(t *testing.T, p *lite.Declarations, input string) lite.Filter {
	t.Helper()
	filter, err := p.Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	return filter
}
