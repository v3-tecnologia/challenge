package domain

import (
	"errors"
	"strings"
)

var (
	ErrValidation  = errors.New("validation error")
	ErrNotFound    = errors.New("not found")
	ErrUnavailable = errors.New("dependency unavailable")
)

type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "validation error: " + strings.Join(e.Problems, "; ")
}
func (e *ValidationError) Unwrap() error { return ErrValidation }
