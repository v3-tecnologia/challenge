package natsq

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

const (
	gyroscope = "gyroscope"
	gps       = "gps"
	photo     = "photo"

	DLQStream   = "TELEMETRY_DLQ"
	dedupWindow = 2 * time.Minute
)

var kinds = []string{gyroscope, gps, photo}

func stream(kind string) string     { return "TELEMETRY_" + strings.ToUpper(kind) }
func subject(kind string) string    { return "telemetry." + kind }
func dlqSubject(kind string) string { return "dlq.telemetry." + kind }

func SetupStreams(ctx context.Context, js jetstream.JetStream) error {
	for _, kind := range kinds {
		_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
			Name:       stream(kind),
			Subjects:   []string{subject(kind)},
			Retention:  jetstream.WorkQueuePolicy,
			Duplicates: dedupWindow,
		})
		if err != nil {
			return fmt.Errorf("create stream %s: %w", stream(kind), err)
		}
	}
	_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     DLQStream,
		Subjects: []string{"dlq.telemetry.>"},
		MaxAge:   30 * 24 * time.Hour,
	})
	return err
}
