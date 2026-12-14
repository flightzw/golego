package plugins

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

type Actor interface {
	GetID() int64
	GetName() string
}

// AuditFields maps audit roles to Go model field names or database column names.
type AuditFields struct {
	CreatorID string
	Creator   string
	UpdaterID string
	Updater   string
}

// DefaultAuditFields returns an independent copy of the built-in field mapping.
func DefaultAuditFields() AuditFields {
	return AuditFields{
		CreatorID: "CreatorID",
		Creator:   "Creator",
		UpdaterID: "UpdaterID",
		Updater:   "Updater",
	}
}

func (f AuditFields) names() [4]string {
	return [4]string{f.CreatorID, f.Creator, f.UpdaterID, f.Updater}
}

type AuditOption func(*auditPlugin)

// WithAuditFields overrides the field mapping. Empty names keep their defaults
// (or the value set by an earlier option).
func WithAuditFields(fields AuditFields) AuditOption {
	return func(p *auditPlugin) {
		if fields.CreatorID != "" {
			p.fields.CreatorID = fields.CreatorID
		}
		if fields.Creator != "" {
			p.fields.Creator = fields.Creator
		}
		if fields.UpdaterID != "" {
			p.fields.UpdaterID = fields.UpdaterID
		}
		if fields.Updater != "" {
			p.fields.Updater = fields.Updater
		}
	}
}

type auditPlugin struct {
	loadActor func(context.Context) Actor
	fields    AuditFields
}

// NewAuditPlugin maintains the configured creator and updater fields.
// Creates set only creator fields; updates set only updater fields.
// Upsert conflict updates preserve creator fields and set updater fields.
// Field names default to DefaultAuditFields when no options are provided.
// Timestamp fields follow GORM's normal behavior.
// Operations with SkipHooks enabled, including UpdateColumn/UpdateColumns,
// bypass actor loading, audit injection, and creation-field protection.
func NewAuditPlugin(loadActor func(context.Context) Actor, opts ...AuditOption) gorm.Plugin {
	p := auditPlugin{loadActor: loadActor, fields: DefaultAuditFields()}
	for _, opt := range opts {
		opt(&p)
	}
	return p
}

func (auditPlugin) Name() string { return "audit" }

func (p auditPlugin) Initialize(db *gorm.DB) error {
	if p.loadActor == nil {
		return errors.New("audit: loadActor is required")
	}
	if err := db.Callback().Create().Before("gorm:create").Register("audit:create", p.injectCreateAudit); err != nil {
		return err
	}
	return db.Callback().Update().Before("gorm:update").Register("audit:update", p.injectUpdateAudit)
}

func (p auditPlugin) auditValues(db *gorm.DB) (clause.Set, bool) {
	if db.Error != nil || db.Statement.SkipHooks || db.Statement.Schema == nil {
		return nil, false
	}
	hasAuditField := false
	for _, name := range p.fields.names() {
		if field := db.Statement.Schema.LookUpField(name); field != nil && field.DBName != "" {
			hasAuditField = true
			break
		}
	}
	if !hasAuditField {
		return nil, false
	}
	actor := p.loadActor(db.Statement.Context)
	if actor == nil {
		_ = db.AddError(errors.New("audit: missing actor in context"))
		return nil, false
	}
	return clause.Set{
		{Column: clause.Column{Name: p.fields.UpdaterID}, Value: actor.GetID()},
		{Column: clause.Column{Name: p.fields.Updater}, Value: actor.GetName()},
	}, true
}

func (p auditPlugin) injectCreateAudit(db *gorm.DB) {
	updates, ok := p.auditValues(db)
	if !ok {
		return
	}
	values := make(clause.Set, 0, 2)
	for i, name := range []string{p.fields.CreatorID, p.fields.Creator} {
		values = append(values, clause.Assignment{Column: clause.Column{Name: name}, Value: updates[i].Value})
	}
	for _, assignment := range values {
		field := db.Statement.Schema.LookUpField(assignment.Column.Name)
		if field == nil || field.DBName == "" {
			continue
		}
		// Audit fields must be included even when Select/Omit restricts the insert.
		omits := make([]string, 0, len(db.Statement.Omits))
		for _, omit := range db.Statement.Omits {
			if !strings.EqualFold(omit, field.Name) && !strings.EqualFold(omit, field.DBName) {
				omits = append(omits, omit)
			}
		}
		db.Statement.Omits = omits
		if len(db.Statement.Selects) > 0 {
			db.Statement.Selects = append(db.Statement.Selects, field.DBName)
		}
		setCreateAuditField(db, field, assignment.Value)
	}
	if db.Error != nil {
		return
	}
	conflict, ok := db.Statement.Clauses["ON CONFLICT"].Expression.(clause.OnConflict)
	if ok && conflict.UpdateAll && !conflict.DoNothing {
		// Materialize GORM's update list before removing immutable creation fields.
		// Clearing UpdateAll prevents gorm:create from expanding it a second time.
		callbacks.ConvertToCreateValues(db.Statement)
		if db.Error != nil {
			return
		}
		conflict, ok = db.Statement.Clauses["ON CONFLICT"].Expression.(clause.OnConflict)
		conflict.UpdateAll = false
	}
	if !ok || conflict.DoNothing || len(conflict.DoUpdates) == 0 {
		return
	}
	conflict.DoUpdates = p.auditAssignments(db.Statement.Schema, conflict.DoUpdates, updates)
	db.Statement.AddClause(conflict)
}

func (p auditPlugin) injectUpdateAudit(db *gorm.DB) {
	updates, ok := p.auditValues(db)
	if !ok {
		return
	}
	// Omit before conversion as ConvertToAssignments also writes values into Model.
	for _, name := range []string{p.fields.CreatorID, p.fields.Creator} {
		if field := db.Statement.Schema.LookUpField(name); field != nil {
			db.Statement.Omits = append(db.Statement.Omits, field.DBName)
		}
	}
	var assignments clause.Set
	if existing, ok := db.Statement.Clauses["SET"]; ok {
		set, ok := existing.Expression.(clause.Set)
		if !ok {
			_ = db.AddError(errors.New("audit: unsupported SET expression"))
			return
		}
		assignments = set
	} else {
		// Preserve business assignments and GORM's primary-key WHERE generation.
		assignments = callbacks.ConvertToAssignments(db.Statement)
	}
	if db.Error != nil {
		return
	}
	// gorm:update uses an existing SET verbatim, so merge audit values into SET
	// after conversion instead of modifying Dest or relying on SetColumn.
	db.Statement.AddClause(p.auditAssignments(db.Statement.Schema, assignments, updates))
	for _, assignment := range updates {
		if field := db.Statement.Schema.LookUpField(assignment.Column.Name); field != nil {
			setAuditModelField(db, field, assignment.Value)
		}
	}
}

func (p auditPlugin) auditAssignments(s *schema.Schema, existing, updates clause.Set) clause.Set {
	auditColumns := make(map[string]bool, 4)
	for _, name := range p.fields.names() {
		if field := s.LookUpField(name); field != nil && field.DBName != "" {
			auditColumns[field.DBName] = true
		}
	}
	result := make(clause.Set, 0, len(existing)+len(updates))
	for _, assignment := range existing {
		field := s.LookUpField(assignment.Column.Name)
		if field != nil && auditColumns[field.DBName] {
			continue
		}
		result = append(result, assignment)
	}
	for _, assignment := range updates {
		if field := s.LookUpField(assignment.Column.Name); field != nil && field.DBName != "" {
			assignment.Column.Name = field.DBName
			result = append(result, assignment)
		}
	}
	return result
}

func setCreateAuditField(db *gorm.DB, field *schema.Field, value any) {
	setMap := func(dest map[string]any) {
		// Remove aliases to avoid assigning the same SQL column twice.
		delete(dest, field.Name)
		dest[field.DBName] = value
	}
	switch dest := db.Statement.Dest.(type) {
	case map[string]any:
		setMap(dest)
	case *map[string]any:
		setMap(*dest)
	case []map[string]any:
		for _, row := range dest {
			setMap(row)
		}
	case *[]map[string]any:
		for _, row := range *dest {
			setMap(row)
		}
	default:
		setAuditModelField(db, field, value)
	}
}

func setAuditModelField(db *gorm.DB, field *schema.Field, value any) {
	set := func(v reflect.Value) {
		if v.CanAddr() {
			_ = db.AddError(field.Set(db.Statement.Context, v, value))
		}
	}
	// ReflectValue belongs to Model on updates; Dest may be a partial struct
	// with incompatible field indexes and must not be passed to field.Set.
	switch v := db.Statement.ReflectValue; v.Kind() {
	case reflect.Struct:
		set(v)
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			set(v.Index(i))
		}
	}
}
