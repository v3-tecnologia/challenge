package config_test

import (
	"strings"
	"testing"

	"telemetry/internal/config"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestInvalid(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"FACE_PROVIDER": "magic", "FACE_SIMILARITY_THRESHOLD": "150", "QUEUE_WORKERS": "0",
		"QUEUE_RETRY_BACKOFF": "1s,never", "FACE_CACHE_TTL": "soon", "LOG_LEVEL": "loud",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, key := range []string{"FACE_PROVIDER", "FACE_SIMILARITY_THRESHOLD", "QUEUE_WORKERS", "QUEUE_RETRY_BACKOFF", "FACE_CACHE_TTL", "LOG_LEVEL"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("%s missing from: %v", key, err)
		}
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.Queue.Workers != 2 || len(cfg.Queue.Backoff) != 3 || cfg.Face.Provider != "none" || cfg.Face.Threshold != 90 {
		t.Fatalf("got %+v", cfg)
	}
}
