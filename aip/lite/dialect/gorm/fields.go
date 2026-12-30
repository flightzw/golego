// Package litegorm adapts lite filters, ordering and list options to GORM.
package litegorm

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"gorm.io/gorm/clause"
)

var ErrInvalidQuery = errors.New("lite/gorm: invalid query")

// FieldMap maps complete public names to column paths. It is not an allowlist.
type FieldMap map[string]string

func copyFields(fields FieldMap) FieldMap { return maps.Clone(fields) }

func resolveColumn(publicPath, declaredColumn string, fields FieldMap) (clause.Column, error) {
	if mapped, ok := fields[publicPath]; ok {
		return parseColumn(mapped)
	}
	if declaredColumn != "" {
		return parseColumn(declaredColumn)
	}
	return parseColumn(publicPath)
}

func parseColumn(path string) (clause.Column, error) {
	parts := strings.Split(path, ".")
	for _, part := range parts {
		if part == "" {
			return clause.Column{}, fmt.Errorf("invalid column path %q", path)
		}
		for i := range len(part) {
			c := part[i]
			valid := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9'
			if !valid {
				return clause.Column{}, fmt.Errorf("invalid column path %q", path)
			}
		}
	}
	result := clause.Column{Name: parts[len(parts)-1]}
	if len(parts) > 1 {
		result.Table = strings.Join(parts[:len(parts)-1], ".")
	}
	return result, nil
}
