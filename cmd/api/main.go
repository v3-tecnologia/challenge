package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/rekognition"

	"telemetry/internal/adapter/api"
	"telemetry/internal/adapter/face"
	"telemetry/internal/adapter/localfs"
	"telemetry/internal/adapter/natsq"
	"telemetry/internal/adapter/postgres"
	"telemetry/internal/config"
	"telemetry/internal/observability"
	"telemetry/internal/usecase"
)

const shutdownTimeout = 15 * time.Second

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if err := run(cfg, log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := observability.InitTracing(ctx, "telemetry-api")
	if err != nil {
		return err
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(flush)
	}()

	db, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}

	storage := localfs.New(cfg.PhotoDir)
	var opts []usecase.Option

	comparator, err := newComparator(ctx, cfg)
	if err != nil {
		return err
	}
	if comparator != nil {
		analyzer := usecase.NewPhotoAnalyzer(db.Photo(), storage, comparator, usecase.AnalyzerConfig{
			SimilarityThreshold: cfg.Face.Threshold,
			MaxReferences:       cfg.Face.MaxRefs,
		}, log)
		opts = append(opts, usecase.WithAnalyzer(analyzer))
	}

	svc := usecase.NewTelemetryService(db.Gyroscope(), db.GPS(), db.Photo(), storage, opts...)

	nc, err := nats.Connect(cfg.NATSURL, nats.Name("telemetry-api"), nats.MaxReconnects(-1))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Drain()
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	if err := natsq.SetupStreams(ctx, js); err != nil {
		return err
	}
	worker := natsq.NewWorker(js, svc, natsq.WorkerConfig{
		Workers: cfg.Queue.Workers, Backoff: cfg.Queue.Backoff, AckWait: cfg.Queue.AckWait,
	}, log)
	if err := worker.Start(ctx); err != nil {
		return err
	}
	defer worker.Stop()

	ingest := usecase.NewIngestService(natsq.NewPublisher(js), storage)
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.NewHandler(ingest, svc, log).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func newComparator(ctx context.Context, cfg config.Config) (usecase.FaceComparator, error) {
	if cfg.Face.Provider != "rekognition" {
		return nil, nil
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := face.NewRekognition(rekognition.NewFromConfig(awsCfg), cfg.Face.Threshold)
	return face.NewCache(client, cfg.Face.CacheTTL, cfg.Face.CacheSize), nil
}
