//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"telemetry/internal/adapter/api"
	"telemetry/internal/adapter/face"
	"telemetry/internal/adapter/localfs"
	"telemetry/internal/adapter/natsq"
	"telemetry/internal/adapter/postgres"
	"telemetry/internal/domain"
	"telemetry/internal/usecase"
	"telemetry/test/natsutil"
)

var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}

type sameBytes struct{}

func (sameBytes) Compare(_ context.Context, a, b domain.FaceImage) (domain.FaceComparison, error) {
	if string(a.Data) == string(b.Data) {
		return domain.FaceComparison{SourceHasFace: true, Similarity: 100}, nil
	}
	return domain.FaceComparison{SourceHasFace: true}, nil
}

type env struct {
	h      http.Handler
	pool   *pgxpool.Pool
	db     *postgres.DB
	device string
}

func setup(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	e := &env{pool: pool, db: db, device: fmt.Sprintf("it-%d", time.Now().UnixNano())}
	t.Cleanup(func() {
		for _, table := range []string{"photo", "gps", "gyroscope"} {
			_, _ = pool.Exec(ctx, "DELETE FROM "+table+" WHERE device_id = $1", e.device)
		}
	})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	storage := localfs.New(t.TempDir())
	analyzer := usecase.NewPhotoAnalyzer(db.Photo(), storage, face.NewCache(sameBytes{}, time.Hour, 100),
		usecase.AnalyzerConfig{SimilarityThreshold: 90, MaxReferences: 5}, log)
	svc := usecase.NewTelemetryService(db.Gyroscope(), db.GPS(), db.Photo(), storage, usecase.WithAnalyzer(analyzer))

	nc, err := nats.Connect(natsutil.Start(t).URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	if err := natsq.SetupStreams(ctx, js); err != nil {
		t.Fatal(err)
	}
	worker := natsq.NewWorker(js, svc, natsq.WorkerConfig{Workers: 2, Backoff: []time.Duration{50 * time.Millisecond}, AckWait: 10 * time.Second}, log)
	if err := worker.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(worker.Stop)

	e.h = api.NewHandler(usecase.NewIngestService(natsq.NewPublisher(js), storage), svc, log).Routes()
	return e
}

func (e *env) do(method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func (e *env) post(t *testing.T, path, body string) {
	t.Helper()
	if rec := e.do("POST", path, body); rec.Code != 202 {
		t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
}

func (e *env) count(table string) (n int) {
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE device_id = $1", e.device).Scan(&n)
	return
}

func (e *env) waitRows(t *testing.T, table string, want int) {
	t.Helper()
	natsutil.Eventually(t, 10*time.Second, fmt.Sprintf("%d row(s) in %s", want, table), func() bool { return e.count(table) == want })
}

func (e *env) photoBody(img []byte, ts string) string {
	return fmt.Sprintf(`{"device_id":%q,"photo":%q,"timestamp":%q}`, e.device, base64.StdEncoding.EncodeToString(img), ts)
}

func TestEndToEnd(t *testing.T) {
	e := setup(t)
	const ts = `"timestamp":"2026-01-01T10:00:00Z"`

	e.post(t, "/telemetry/gyroscope", fmt.Sprintf(`{"device_id":%q,"x":1.5,"y":2.5,"z":3.5,%s}`, e.device, ts))
	e.post(t, "/telemetry/gps", fmt.Sprintf(`{"device_id":%q,"latitude":-23.5,"longitude":-46.6,%s}`, e.device, ts))
	e.post(t, "/telemetry/photo", e.photoBody(jpeg, "2026-01-01T10:00:00Z"))
	for _, table := range []string{"gyroscope", "gps", "photo"} {
		e.waitRows(t, table, 1)
	}

	var x, y, z float64
	if err := e.pool.QueryRow(context.Background(), "SELECT x,y,z FROM gyroscope WHERE device_id=$1", e.device).Scan(&x, &y, &z); err != nil {
		t.Fatal(err)
	}
	if x != 1.5 || y != 2.5 || z != 3.5 {
		t.Fatalf("stored %v %v %v", x, y, z)
	}

	var items []struct{ Latitude float64 }
	_ = json.Unmarshal(e.do("GET", "/telemetry/gps?device_id="+e.device, "").Body.Bytes(), &items)
	if len(items) != 1 || items[0].Latitude != -23.5 {
		t.Fatalf("read API: %v", items)
	}

	e.post(t, "/telemetry/gps", fmt.Sprintf(`{"device_id":%q,"latitude":-23.5,"longitude":-46.6,%s}`, e.device, ts))
	if rec := e.do("POST", "/telemetry/gps", fmt.Sprintf(`{"device_id":%q}`, e.device)); rec.Code != 400 {
		t.Fatalf("got %d", rec.Code)
	}
	time.Sleep(300 * time.Millisecond)
	if n := e.count("gps"); n != 1 {
		t.Fatalf("rows = %d", n)
	}
}
