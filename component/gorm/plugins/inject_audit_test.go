package plugins_test

import (
	"context"
	"testing"
	"time"

	"github.com/flightzw/golego/component/gorm/plugins"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type actor struct{}

func (actor) GetID() int64    { return 42 }
func (actor) GetName() string { return "trusted" }

type record struct {
	ID        uint
	Name      string
	CreatorID int64
	Creator   string
	CreatedAt time.Time
	UpdaterID int64
	Updater   string
	UpdatedAt time.Time
}
type customRecord struct {
	ID        uint
	Name      string
	CreatorID int64     `gorm:"column:made_by_id"`
	Creator   string    `gorm:"column:made_by"`
	CreatedAt time.Time `gorm:"column:made_at"`
	UpdaterID int64
	Updater   string
	UpdatedAt time.Time
}

var gormTime = time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

func openDB(t *testing.T, opts ...plugins.AuditOption) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NowFunc: func() time.Time { return gormTime }})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err = db.Use(plugins.NewAuditPlugin(func(context.Context) plugins.Actor { return actor{} }, opts...)); err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&record{}, &customRecord{}); err != nil {
		t.Fatal(err)
	}
	return db
}
func seed(t *testing.T, db *gorm.DB) record {
	t.Helper()
	r := record{Name: "before"}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	if r.CreatorID != 42 || r.Creator != "trusted" || r.UpdaterID != 0 || r.Updater != "" || !r.CreatedAt.Equal(gormTime) || !r.UpdatedAt.Equal(gormTime) {
		t.Fatalf("create audit incorrect: %+v", r)
	}
	return r
}

func TestCreateOnlySetsCreatorFields(t *testing.T) {
	db := openDB(t)
	rows := []record{
		{Name: "default"},
		{Name: "supplied", CreatorID: 999, Creator: "forged", UpdaterID: 7, Updater: "previous"},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var got []record
	if err := db.Order("id").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("unexpected rows: %+v", got)
	}
	for _, r := range got {
		if r.CreatorID != 42 || r.Creator != "trusted" {
			t.Fatalf("creator not injected: %+v", r)
		}
	}
	if got[0].UpdaterID != 0 || got[0].Updater != "" || got[1].UpdaterID != 7 || got[1].Updater != "previous" {
		t.Fatalf("create changed updater fields: %+v", got)
	}
	values := map[string]any{"name": "map"}
	if err := db.Model(&record{}).Create(values).Error; err != nil {
		t.Fatal(err)
	}
	var mapped record
	if err := db.Where("name = ?", "map").First(&mapped).Error; err != nil {
		t.Fatal(err)
	}
	if mapped.CreatorID != 42 || mapped.Creator != "trusted" || mapped.UpdaterID != 0 || mapped.Updater != "" {
		t.Fatalf("map create audit incorrect: %+v", mapped)
	}
}

func TestBasicCreateMapUpdateAndBatch(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	if err := db.Model(&r).Select("name").Omit("updater_id", "updated_at").Updates(map[string]any{"name": "after", "creator_id": 999}).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "after" || got.CreatorID != 42 || got.UpdaterID != 42 || !got.UpdatedAt.Equal(gormTime) {
		t.Fatalf("map update incorrect: %+v", got)
	}
	batch := []record{{Name: "one"}, {Name: "two"}}
	if err := db.Create(&batch).Error; err != nil {
		t.Fatal(err)
	}
	for _, r := range batch {
		if r.CreatorID != 42 || !r.CreatedAt.Equal(gormTime) {
			t.Fatalf("batch incorrect: %+v", r)
		}
	}
}
func TestStructUpdateUsesGORMClock(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	if err := db.Model(&r).Updates(record{Name: "after"}).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "after" || !got.UpdatedAt.Equal(gormTime) {
		t.Errorf("unexpected GORM timestamp: got %v want %v", got.UpdatedAt, gormTime)
	}
}
func TestPartialStructUpdate(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	if err := db.Model(&r).Updates(struct{ Name string }{Name: "after"}).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "after" || got.UpdaterID != 42 || !got.UpdatedAt.Equal(gormTime) {
		t.Fatalf("partial update incorrect: %+v", got)
	}
}
func TestMapFieldNameSpoof(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	tx := db.Model(&r).Updates(map[string]any{"UpdaterID": int64(999), "Updater": "forged", "UpdatedAt": gormTime})
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.UpdaterID != 42 || got.Updater != "trusted" || !got.UpdatedAt.Equal(gormTime) {
		t.Errorf("caller audit values won: %+v", got)
	}
}
func TestCustomCreationColumns(t *testing.T) {
	db := openDB(t)
	r := customRecord{Name: "before"}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&r).Updates(map[string]any{"made_by_id": int64(999), "made_by": "forged"}).Error; err != nil {
		t.Fatal(err)
	}
	var got customRecord
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.CreatorID != 42 || got.Creator != "trusted" || !got.CreatedAt.Equal(gormTime) {
		t.Errorf("creation audit overwritten with custom columns: %+v", got)
	}
}
func TestUpsertCreationAudit(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	// Emulate a row originally created by another actor.
	sqlDB, _ := db.DB()
	if _, err := sqlDB.Exec("UPDATE records SET creator_id = 7, creator = 'original' WHERE id = ?", r.ID); err != nil {
		t.Fatal(err)
	}
	replacement := record{ID: r.ID, Name: "replacement"}
	if err := db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&replacement).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.CreatorID != 7 || got.Creator != "original" {
		t.Errorf("upsert replaced original creator: %+v", got)
	}
}

func TestExistingSetPreservesBusinessAssignments(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	original := clause.Set{
		{Column: clause.Column{Name: "name"}, Value: gorm.Expr("name || ?", "-changed")},
		{Column: clause.Column{Name: "CreatorID"}, Value: int64(999)},
		{Column: clause.Column{Name: "UpdaterID"}, Value: int64(999)},
		{Column: clause.Column{Name: "updated_at"}, Value: gormTime},
	}
	tx := db.Model(&r).Where("id = ?", r.ID).Clauses(original).Updates(map[string]any{"name": "ignored"})
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "before-changed" || got.CreatorID != 42 || got.UpdaterID != 42 || !got.UpdatedAt.Equal(gormTime) {
		t.Fatalf("incorrect SET merge: %+v", got)
	}
	if original[1].Value != int64(999) {
		t.Fatal("mutated caller SET")
	}
}

func TestSaveBatchUsesGORMClock(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	rows := []record{{ID: r.ID, Name: "replacement"}, {Name: "new"}}
	if err := db.Save(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var got []record
	if err := db.Order("id").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	for _, r := range got {
		if !r.CreatedAt.Equal(gormTime) || !r.UpdatedAt.Equal(gormTime) {
			t.Errorf("Save batch clock incorrect: %+v", r)
		}
	}
}

func TestMissingActorStopsWrite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err = db.AutoMigrate(&record{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Use(plugins.NewAuditPlugin(func(context.Context) plugins.Actor { return nil })); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&record{Name: "rejected"}).Error; err == nil {
		t.Fatal("expected missing actor error")
	}
	var count int64
	if err = db.Model(&record{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("unexpected inserted rows: %d", count)
	}
}

func TestExplicitUpsertProtectsCreationAudit(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	conflict := clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.Assignments(map[string]any{"name": "changed", "creator_id": 999, "updater_id": 999})}
	if err := db.Clauses(conflict).Create(&record{ID: r.ID}).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "changed" || got.CreatorID != 42 || !got.CreatedAt.Equal(gormTime) || got.UpdaterID != 42 || !got.UpdatedAt.Equal(gormTime) {
		t.Fatalf("incorrect explicit upsert: %+v", got)
	}
}

func TestUpsertDoNothing(t *testing.T) {
	db := openDB(t)
	r := seed(t, db)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&record{ID: r.ID, Name: "ignored"}).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "before" || !got.UpdatedAt.Equal(gormTime) {
		t.Fatalf("DoNothing changed existing row: %+v", got)
	}
}

func TestTimestampBehaviorMatchesGORM(t *testing.T) {
	callerTime := gormTime.Add(-time.Hour)
	cases := []struct {
		name   string
		update func(*gorm.DB, *record) *gorm.DB
	}{
		{"map", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).Updates(map[string]any{"name": "after"})
		}},
		{"struct", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).Updates(record{Name: "after"})
		}},
		{"omit timestamp", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).Omit("UpdatedAt").Update("name", "after")
		}},
		{"skip hooks", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).UpdateColumn("name", "after")
		}},
		{"explicit timestamps", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).Updates(map[string]any{"created_at": callerTime, "updated_at": callerTime})
		}},
		{"existing SET", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).Where("id = ?", r.ID).Clauses(clause.Assignments(map[string]any{"name": "after"})).Updates(map[string]any{})
		}},
		{"upsert", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&record{ID: r.ID, Name: "after"})
		}},
		{"batch save", func(db *gorm.DB, r *record) *gorm.DB {
			rows := []record{{ID: r.ID, Name: "after"}}
			return db.Save(&rows)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var results [2]record
			for i := range results {
				db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NowFunc: func() time.Time { return gormTime }})
				if err != nil {
					t.Fatal(err)
				}
				sqlDB, err := db.DB()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = sqlDB.Close() })
				if i == 1 {
					if err := db.Use(plugins.NewAuditPlugin(func(context.Context) plugins.Actor { return actor{} })); err != nil {
						t.Fatal(err)
					}
				}
				if err := db.AutoMigrate(&record{}); err != nil {
					t.Fatal(err)
				}
				r := record{Name: "before"}
				if err := db.Create(&r).Error; err != nil {
					t.Fatal(err)
				}
				db = db.Session(&gorm.Session{NowFunc: func() time.Time { return gormTime.Add(time.Hour) }})
				if err := tc.update(db, &r).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.First(&results[i], r.ID).Error; err != nil {
					t.Fatal(err)
				}
			}
			if !results[0].CreatedAt.Equal(results[1].CreatedAt) || !results[0].UpdatedAt.Equal(results[1].UpdatedAt) {
				t.Fatalf("timestamp behavior differs: plain GORM %+v; audited %+v", results[0], results[1])
			}
		})
	}
}

func TestActorAuditWithoutTimestamps(t *testing.T) {
	type actorOnlyRecord struct {
		ID        uint
		Name      string
		CreatorID int64
		Creator   string
		UpdaterID int64
		Updater   string
	}
	db := openDB(t)
	if err := db.AutoMigrate(&actorOnlyRecord{}); err != nil {
		t.Fatal(err)
	}
	r := actorOnlyRecord{Name: "before"}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&r).Updates(map[string]any{"name": "after", "creator_id": 999, "updater_id": 999}).Error; err != nil {
		t.Fatal(err)
	}
	var got actorOnlyRecord
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != "after" || got.CreatorID != 42 || got.Creator != "trusted" || got.UpdaterID != 42 || got.Updater != "trusted" {
		t.Fatalf("actor-only audit incorrect: %+v", got)
	}
}

func TestTimestampOnlyModelDoesNotRequireActor(t *testing.T) {
	type timestampOnlyRecord struct {
		ID        uint
		CreatedAt time.Time
		UpdatedAt time.Time
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NowFunc: func() time.Time { return gormTime }})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Use(plugins.NewAuditPlugin(func(context.Context) plugins.Actor {
		t.Error("actor loader called for a model without actor fields")
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&timestampOnlyRecord{}); err != nil {
		t.Fatal(err)
	}
	r := timestampOnlyRecord{}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	if !r.CreatedAt.Equal(gormTime) || !r.UpdatedAt.Equal(gormTime) {
		t.Fatalf("timestamps incorrect: %+v", r)
	}
}

func TestConfiguredAuditFields(t *testing.T) {
	type configuredRecord struct {
		ID         uint
		Name       string
		AuthorID   int64  `gorm:"column:author_key"`
		AuthorName string `gorm:"column:author_label"`
		EditorID   int64  `gorm:"column:editor_key"`
		EditorName string `gorm:"column:editor_label"`
		// These names are ordinary business fields when a custom mapping is used.
		CreatorID int64
		Updater   string
		CreatedAt time.Time
		UpdatedAt time.Time
	}
	mappings := []struct {
		name   string
		fields plugins.AuditFields
	}{
		{"model names", plugins.AuditFields{CreatorID: "AuthorID", Creator: "AuthorName", UpdaterID: "EditorID", Updater: "EditorName"}},
		{"column names", plugins.AuditFields{CreatorID: "author_key", Creator: "author_label", UpdaterID: "editor_key", Updater: "editor_label"}},
	}
	for _, mapping := range mappings {
		t.Run(mapping.name, func(t *testing.T) {
			db := openDB(t, plugins.WithAuditFields(mapping.fields))
			if err := db.AutoMigrate(&configuredRecord{}); err != nil {
				t.Fatal(err)
			}
			r := configuredRecord{Name: "before", AuthorID: 999, AuthorName: "forged", EditorID: 999, EditorName: "forged", CreatorID: 800, Updater: "business"}
			if err := db.Omit("AuthorID", "author_label", "EditorID", "editor_label").Create(&r).Error; err != nil {
				t.Fatal(err)
			}
			if r.AuthorID != 42 || r.AuthorName != "trusted" || r.EditorID != 999 || r.EditorName != "forged" || r.CreatorID != 800 || r.Updater != "business" {
				t.Fatalf("custom create incorrect: %+v", r)
			}
			if err := db.Model(&r).Select("*").Omit("EditorID", "editor_label").Updates(map[string]any{
				"name": "after", "AuthorID": 999, "author_label": "forged", "EditorID": 999, "editor_label": "forged", "CreatorID": 900,
			}).Error; err != nil {
				t.Fatal(err)
			}
			var got configuredRecord
			if err := db.First(&got, r.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.Name != "after" || got.AuthorID != 42 || got.AuthorName != "trusted" || got.EditorID != 42 || got.EditorName != "trusted" || got.CreatorID != 900 {
				t.Fatalf("custom update incorrect: %+v", got)
			}
			assignments := clause.Assignments(map[string]any{"name": "via SET", "author_key": 999, "editor_label": "forged"})
			if err := db.Model(&r).Where("id = ?", r.ID).Clauses(assignments).Updates(map[string]any{}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.First(&got, r.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.Name != "via SET" || got.AuthorID != 42 || got.EditorName != "trusted" {
				t.Fatalf("custom SET incorrect: %+v", got)
			}
			// Change the original creator so an upsert must retain a different actor.
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sqlDB.Exec("UPDATE configured_records SET author_key = 7, author_label = 'original' WHERE id = ?", r.ID); err != nil {
				t.Fatal(err)
			}
			if err := db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&configuredRecord{ID: r.ID, Name: "upsert"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.First(&got, r.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.Name != "upsert" || got.AuthorID != 7 || got.AuthorName != "original" || got.EditorID != 42 || got.EditorName != "trusted" {
				t.Fatalf("custom upsert incorrect: %+v", got)
			}
		})
	}
}

func TestPartialAuditFieldConfiguration(t *testing.T) {
	type partiallyConfiguredRecord struct {
		ID          uint
		CreatedByID int64
		Creator     string
		UpdaterID   int64
		Updater     string
	}
	db := openDB(t, plugins.WithAuditFields(plugins.AuditFields{CreatorID: "CreatedByID"}))
	if err := db.AutoMigrate(&partiallyConfiguredRecord{}); err != nil {
		t.Fatal(err)
	}
	r := partiallyConfiguredRecord{}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	if r.CreatedByID != 42 || r.Creator != "trusted" || r.UpdaterID != 0 || r.Updater != "" {
		t.Fatalf("partial mapping incorrect: %+v", r)
	}
	// Changing a returned default value must not change subsequent plugins.
	defaults := plugins.DefaultAuditFields()
	defaults.CreatorID = "Changed"
	if got := plugins.DefaultAuditFields(); got.CreatorID != "CreatorID" {
		t.Fatalf("defaults were mutated: %+v", got)
	}
}

func TestSkipHooksBypassesAudit(t *testing.T) {
	cases := []struct {
		name          string
		update        func(*gorm.DB, *record) *gorm.DB
		wantCreatorID int64
		wantUpdaterID int64
	}{
		{"UpdateColumn", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).UpdateColumn("name", "after")
		}, 7, 8},
		{"UpdateColumns map", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).UpdateColumns(map[string]any{"name": "after"})
		}, 7, 8},
		{"UpdateColumns struct", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).UpdateColumns(record{Name: "after"})
		}, 7, 8},
		{"UpdateColumns explicit audit values", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Model(r).UpdateColumns(map[string]any{"name": "after", "creator_id": 99, "updater_id": 100})
		}, 99, 100},
		{"session SkipHooks", func(db *gorm.DB, r *record) *gorm.DB {
			return db.Session(&gorm.Session{SkipHooks: true}).Model(r).Updates(map[string]any{"name": "after", "creator_id": 99, "updater_id": 100})
		}, 99, 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NowFunc: func() time.Time { return gormTime }})
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sqlDB.Close() })
			if err := db.AutoMigrate(&record{}); err != nil {
				t.Fatal(err)
			}
			r := record{Name: "before", CreatorID: 7, Creator: "original", UpdaterID: 8, Updater: "previous"}
			if err := db.Create(&r).Error; err != nil {
				t.Fatal(err)
			}
			actorCalls := 0
			if err := db.Use(plugins.NewAuditPlugin(func(context.Context) plugins.Actor {
				actorCalls++
				return nil
			})); err != nil {
				t.Fatal(err)
			}
			db = db.Session(&gorm.Session{NowFunc: func() time.Time { return gormTime.Add(time.Hour) }})
			if err := tc.update(db, &r).Error; err != nil {
				t.Fatal(err)
			}
			if actorCalls != 0 {
				t.Fatalf("actor loaded %d times for skipped operation", actorCalls)
			}
			var got record
			if err := db.First(&got, r.ID).Error; err != nil {
				t.Fatal(err)
			}
			if got.Name != "after" || got.CreatorID != tc.wantCreatorID || got.UpdaterID != tc.wantUpdaterID || got.Creator != "original" || got.Updater != "previous" || !got.UpdatedAt.Equal(gormTime) {
				t.Fatalf("skipped update incorrect: %+v", got)
			}
			// SkipHooks must not leak into the next ordinary update.
			if err := db.Model(&r).Update("name", "requires actor").Error; err == nil {
				t.Fatal("ordinary update should require an actor")
			}
			if actorCalls != 1 {
				t.Fatalf("ordinary update loaded actor %d times", actorCalls)
			}
		})
	}
}

func TestSkipHooksCreateBypassesAudit(t *testing.T) {
	db := openDB(t)
	r := record{Name: "manual", CreatorID: 7, Creator: "original", UpdaterID: 8, Updater: "previous"}
	if err := db.Session(&gorm.Session{SkipHooks: true}).Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	var got record
	if err := db.First(&got, r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.CreatorID != 7 || got.Creator != "original" || got.UpdaterID != 8 || got.Updater != "previous" {
		t.Fatalf("skipped create changed audit fields: %+v", got)
	}
}
