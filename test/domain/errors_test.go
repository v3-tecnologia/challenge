package domain_test

import (
	"errors"
	"testing"

	"telemetry/internal/domain"
)

func TestValidationError(t *testing.T) {
	err := error(&domain.ValidationError{Problems: []string{"a", "b"}})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatal("does not unwrap to ErrValidation")
	}
	if err.Error() != "validation error: a; b" {
		t.Fatalf("got %q", err.Error())
	}
}
