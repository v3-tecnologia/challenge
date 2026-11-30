package api

import (
	"log/slog"
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"telemetry/internal/usecase"
)

type Handler struct {
	ingest *usecase.IngestService
	svc    *usecase.TelemetryService
	log    *slog.Logger
}

func NewHandler(ingest *usecase.IngestService, svc *usecase.TelemetryService, log *slog.Logger) *Handler {
	return &Handler{ingest: ingest, svc: svc, log: log}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /telemetry/gyroscope", create[gyroscopeRequest](h, h.ingest.IngestGyroscope))
	mux.HandleFunc("POST /telemetry/gps", create[gpsRequest](h, h.ingest.IngestGPS))
	mux.HandleFunc("POST /telemetry/photo", create[photoRequest](h, h.ingest.IngestPhoto))
	mux.HandleFunc("GET /telemetry/gyroscope", list(h, h.svc.ListGyroscope, newGyroscopeResponse))
	mux.HandleFunc("GET /telemetry/gps", list(h, h.svc.ListGPS, newGPSResponse))
	mux.HandleFunc("GET /telemetry/photo", list(h, h.svc.ListPhotos, newPhotoResponse))
	mux.HandleFunc("GET /telemetry/photo/{id}", h.getPhoto)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {})
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /openapi.yaml", serveSpec)
	mux.HandleFunc("GET /docs", serveDocs)

	return otelhttp.NewHandler(h.observe(mux), "http",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method + " " + r.URL.Path }),
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/metrics" && r.URL.Path != "/healthz" }))
}
