package domain_test

import (
	"errors"
	"testing"
	"time"

	"telemetry/internal/domain"
)

func TestFilterNormalize(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-time.Hour)

	if f, err := (domain.Filter{}).Normalize(); err != nil || f.Limit != domain.DefaultLimit {
		t.Fatalf("default: %v %+v", err, f)
	}
	if f, _ := (domain.Filter{Limit: 999999}).Normalize(); f.Limit != domain.MaxLimit {
		t.Fatalf("limit = %d", f.Limit)
	}
	for _, bad := range []domain.Filter{{Limit: -1}, {From: &now, To: &earlier}} {
		if _, err := bad.Normalize(); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("%+v: got %v", bad, err)
		}
	}
}
