package storage_test

import (
	"context"
	"testing"

	"telemetry/internal/adapter/localfs"
)

func TestInvalidKeys(t *testing.T) {
	ctx := context.Background()
	s := localfs.New(t.TempDir())
	for _, key := range []string{"../etc/passwd", "ab/../../x", "/abs", "", "ab/short"} {
		if s.Save(ctx, key, []byte("x")) == nil {
			t.Errorf("Save(%q) succeeded", key)
		}
		if _, err := s.Load(ctx, key); err == nil {
			t.Errorf("Load(%q) succeeded", key)
		}
	}
}
