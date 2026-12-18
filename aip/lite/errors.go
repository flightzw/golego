package lite

import (
	"errors"
	"fmt"
)

// ErrInvalidFilter identifies parsing and validation failures.
var ErrInvalidFilter = errors.New("lite: invalid filter")

// ErrorKind distinguishes syntax, type, field, operation, value, interval and resource errors.
type ErrorKind string

const (
	KindSyntax   ErrorKind = "syntax"
	KindField    ErrorKind = "field"
	KindType     ErrorKind = "type"
	KindOperator ErrorKind = "operator"
	KindValue    ErrorKind = "value"
	KindConflict ErrorKind = "conflict"
	KindRange    ErrorKind = "range"
	KindLimit    ErrorKind = "limit"
)

// Error reports a zero-based byte offset in the original filter.
type Error struct {
	Kind    ErrorKind
	Offset  int
	Field   string
	Message string
}

func (e *Error) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("lite: %s at byte %d, field %q: %s", e.Kind, e.Offset, e.Field, e.Message)
	}
	return fmt.Sprintf("lite: %s at byte %d: %s", e.Kind, e.Offset, e.Message)
}

func (e *Error) Unwrap() error { return ErrInvalidFilter }

func filterError(kind ErrorKind, offset int, field, message string) error {
	return &Error{Kind: kind, Offset: offset, Field: field, Message: message}
}
