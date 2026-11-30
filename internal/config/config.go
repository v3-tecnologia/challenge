package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL string
	HTTPAddr    string
	PhotoDir    string
	NATSURL     string
	LogLevel    slog.Level
	Queue       Queue
	Face        Face
}

type Queue struct {
	Workers int
	Backoff []time.Duration
	AckWait time.Duration
}

type Face struct {
	Provider  string
	Threshold float64
	MaxRefs   int
	CacheTTL  time.Duration
	CacheSize int
}

func Load(getenv func(string) string) (Config, error) {
	var errs []error
	get := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	integer := func(key, def string) int {
		n, err := strconv.Atoi(get(key, def))
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("%s must be an integer >= 1", key))
		}
		return n
	}
	duration := func(key, value string) time.Duration {
		d, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s must hold positive durations such as 30s, got %q", key, value))
		}
		return d
	}

	c := Config{
		DatabaseURL: get("DATABASE_URL", "postgres://telemetry:telemetry@localhost:5432/telemetry?sslmode=disable"),
		HTTPAddr:    get("HTTP_ADDR", ":8080"),
		PhotoDir:    get("PHOTO_DIR", "./data/photos"),
		NATSURL:     get("NATS_URL", "nats://localhost:4222"),
		Queue: Queue{
			Workers: integer("QUEUE_WORKERS", "2"),
			AckWait: duration("QUEUE_ACK_WAIT", get("QUEUE_ACK_WAIT", "30s")),
		},
		Face: Face{
			Provider:  get("FACE_PROVIDER", "none"),
			MaxRefs:   integer("FACE_MAX_REFERENCES", "5"),
			CacheTTL:  duration("FACE_CACHE_TTL", get("FACE_CACHE_TTL", "24h")),
			CacheSize: integer("FACE_CACHE_SIZE", "1000"),
		},
	}
	for _, raw := range strings.Split(get("QUEUE_RETRY_BACKOFF", "1s,5s,30s"), ",") {
		c.Queue.Backoff = append(c.Queue.Backoff, duration("QUEUE_RETRY_BACKOFF", raw))
	}

	var err error
	if c.Face.Threshold, err = strconv.ParseFloat(get("FACE_SIMILARITY_THRESHOLD", "90"), 64); err != nil || c.Face.Threshold < 0 || c.Face.Threshold > 100 {
		errs = append(errs, errors.New("FACE_SIMILARITY_THRESHOLD must be a number between 0 and 100"))
	}
	if c.Face.Provider != "none" && c.Face.Provider != "rekognition" {
		errs = append(errs, fmt.Errorf("FACE_PROVIDER must be none or rekognition, got %q", c.Face.Provider))
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	return c, errors.Join(errs...)
}
