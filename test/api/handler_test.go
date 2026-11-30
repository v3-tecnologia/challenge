package api_test

import (
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"telemetry/internal/adapter/api"
	"telemetry/internal/usecase"
	"telemetry/test/fake"
)

var (
	jpeg    = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	jpegB64 = base64.StdEncoding.EncodeToString(jpeg)
)

const ts = `"timestamp":"2026-01-01T10:00:00Z"`

type env struct {
	h   http.Handler
	st  *fake.Store
	pub *fake.InlinePublisher
}

func newEnv() *env {
	st := &fake.Store{}
	files := fake.NewStorage()
	svc := usecase.NewTelemetryService(st.Gyroscope(), st.GPS(), st.Photo(), files)
	pub := &fake.InlinePublisher{Target: svc}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &env{h: api.NewHandler(usecase.NewIngestService(pub, files), svc, log).Routes(), st: st, pub: pub}
}

func (e *env) do(method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestCreate(t *testing.T) {
	tests := []struct {
		name, path, body string
		want, published  int
	}{
		{"gyroscope ok with zero values", "/telemetry/gyroscope", `{"device_id":"d","x":0,"y":0,"z":0,` + ts + `}`, 202, 1},
		{"gyroscope missing field", "/telemetry/gyroscope", `{"device_id":"d","x":1,"y":2,` + ts + `}`, 400, 0},
		{"malformed json", "/telemetry/gyroscope", `{`, 400, 0},
		{"gps ok", "/telemetry/gps", `{"device_id":"d","latitude":-23.5,"longitude":-46.6,` + ts + `}`, 202, 1},
		{"gps missing fields", "/telemetry/gps", `{"device_id":"d",` + ts + `}`, 400, 0},
		{"photo ok", "/telemetry/photo", `{"device_id":"d","photo":"` + jpegB64 + `",` + ts + `}`, 202, 1},
		{"photo missing", "/telemetry/photo", `{"device_id":"d",` + ts + `}`, 400, 0},
		{"photo not an image", "/telemetry/photo", `{"device_id":"d","photo":"aGVsbG8=",` + ts + `}`, 400, 0},
		{"photo bad base64", "/telemetry/photo", `{"device_id":"d","photo":"%%%",` + ts + `}`, 400, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			rec := e.do("POST", tt.path, tt.body)
			if rec.Code != tt.want || e.pub.Count != tt.published {
				t.Fatalf("status %d (want %d), published %d (want %d): %s", rec.Code, tt.want, e.pub.Count, tt.published, rec.Body)
			}
		})
	}
}
