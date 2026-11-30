package natsq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"telemetry/internal/domain"
)

var (
	errPermanent = errors.New("permanent failure")
	tracer       = otel.Tracer("telemetry/natsq")

	messages = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "telemetry_queue_messages_total", Help: "Consumed messages by queue and outcome (processed, retry, dlq).",
	}, []string{"queue", "outcome"})
	processing = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "telemetry_queue_processing_seconds", Help: "Time spent processing one message.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"queue"})
)

type Processor interface {
	SaveGyroscope(ctx context.Context, g *domain.Gyroscope) error
	SaveGPS(ctx context.Context, g *domain.GPS) error
	SavePhoto(ctx context.Context, p *domain.Photo) error
}

type WorkerConfig struct {
	Workers int
	Backoff []time.Duration
	AckWait time.Duration
}

type Worker struct {
	js       jetstream.JetStream
	proc     Processor
	cfg      WorkerConfig
	log      *slog.Logger
	inflight sync.WaitGroup
	stops    []func()
}

func NewWorker(js jetstream.JetStream, proc Processor, cfg WorkerConfig, log *slog.Logger) *Worker {
	return &Worker{js: js, proc: proc, cfg: cfg, log: log}
}

func (w *Worker) maxAttempts() int { return len(w.cfg.Backoff) + 1 }

func (w *Worker) Start(ctx context.Context) error {
	for _, kind := range kinds {
		for _, outcome := range []string{"processed", "retry", "dlq"} {
			messages.WithLabelValues(kind, outcome)
		}
		cons, err := w.js.CreateOrUpdateConsumer(ctx, stream(kind), jetstream.ConsumerConfig{
			Durable:    kind + "-worker",
			AckPolicy:  jetstream.AckExplicitPolicy,
			AckWait:    w.cfg.AckWait,
			MaxDeliver: w.maxAttempts() + 2,
		})
		if err != nil {
			return fmt.Errorf("create consumer for %s: %w", kind, err)
		}
		for i := 0; i < w.cfg.Workers; i++ {
			cc, err := cons.Consume(func(msg jetstream.Msg) { w.handle(kind, msg) }, jetstream.PullMaxMessages(1))
			if err != nil {
				return fmt.Errorf("consume %s: %w", kind, err)
			}
			w.stops = append(w.stops, cc.Stop)
		}
		w.log.Info("queue consumer started", "queue", kind, "workers", w.cfg.Workers, "max_attempts", w.maxAttempts())
	}
	return nil
}

func (w *Worker) Stop() {
	for _, stop := range w.stops {
		stop()
	}
	w.inflight.Wait()
}

func (w *Worker) handle(kind string, msg jetstream.Msg) {
	w.inflight.Add(1)
	defer w.inflight.Done()

	attempt := 1
	if meta, err := msg.Metadata(); err == nil {
		attempt = int(meta.NumDelivered)
	}
	ctx, cancel := context.WithTimeout(context.Background(), w.cfg.AckWait*8/10)
	defer cancel()
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.HeaderCarrier(msg.Headers()))
	ctx, span := tracer.Start(ctx, "consume "+kind,
		trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(attribute.Int("attempt", attempt)))
	defer span.End()
	log := w.log.With("queue", kind, "attempt", attempt, "max_attempts", w.maxAttempts(), "trace_id", span.SpanContext().TraceID().String())

	start := time.Now()
	err := w.dispatch(ctx, kind, msg.Data())
	processing.WithLabelValues(kind).Observe(time.Since(start).Seconds())
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	switch {
	case err == nil:
		messages.WithLabelValues(kind, "processed").Inc()
		log.Info("message processed", "duration_ms", time.Since(start).Milliseconds())
		_ = msg.Ack()
	case errors.Is(err, errPermanent) || errors.Is(err, domain.ErrValidation):
		messages.WithLabelValues(kind, "dlq").Inc()
		log.Error("permanent failure, sending to DLQ", "err", err)
		w.deadLetter(ctx, kind, msg, err, attempt, log)
	case attempt >= w.maxAttempts():
		messages.WithLabelValues(kind, "dlq").Inc()
		log.Error("retries exhausted, sending to DLQ", "err", err)
		w.deadLetter(ctx, kind, msg, err, attempt, log)
	default:
		messages.WithLabelValues(kind, "retry").Inc()
		delay := w.cfg.Backoff[attempt-1]
		log.Warn("processing failed, will retry", "err", err, "retry_in", delay.String())
		_ = msg.NakWithDelay(delay)
	}
}

func decodeAndSave[T any](ctx context.Context, data []byte, save func(context.Context, *T) error) error {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("%w: malformed message: %v", errPermanent, err)
	}
	return save(ctx, &v)
}

func (w *Worker) dispatch(ctx context.Context, kind string, data []byte) error {
	switch kind {
	case gyroscope:
		return decodeAndSave(ctx, data, w.proc.SaveGyroscope)
	case gps:
		return decodeAndSave(ctx, data, w.proc.SaveGPS)
	default:
		return decodeAndSave(ctx, data, w.proc.SavePhoto)
	}
}

func (w *Worker) deadLetter(ctx context.Context, kind string, msg jetstream.Msg, cause error, attempt int, log *slog.Logger) {
	dead := &nats.Msg{Subject: dlqSubject(kind), Data: msg.Data(), Header: nats.Header{}}
	dead.Header.Set("X-Error", cause.Error())
	dead.Header.Set("X-Original-Subject", subject(kind))
	dead.Header.Set("X-Attempts", strconv.Itoa(attempt))
	dead.Header.Set("X-Failed-At", time.Now().UTC().Format(time.RFC3339))

	if _, err := w.js.PublishMsg(ctx, dead); err != nil {
		log.Error("could not publish to DLQ, keeping message for redelivery", "err", err)
		_ = msg.NakWithDelay(w.cfg.Backoff[len(w.cfg.Backoff)-1])
		return
	}
	_ = msg.Ack()
}
