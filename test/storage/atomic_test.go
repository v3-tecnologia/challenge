package storage_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telemetry/internal/adapter/localfs"
	"telemetry/internal/domain"
)

func TestSaveLoad(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := localfs.New(dir)
	key := "ab/" + strings.Repeat("a", 64)

	if _, err := s.Load(ctx, key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Save(ctx, key, []byte("data")); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Load(ctx, key)
	if err != nil || !bytes.Equal(got, []byte("data")) {
		t.Fatalf("got %q %v", got, err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "ab"))
	if len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
}
