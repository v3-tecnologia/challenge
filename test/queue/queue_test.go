package queue_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"telemetry/internal/adapter/natsq"
	"telemetry/internal/domain"
	"telemetry/test/natsutil"
)

type proc struct {
	mu        sync.Mutex
	attempts  map[string]int
	failFirst int
	err       error
	gyros     []domain.Gyroscope
	gpss      []domain.GPS
	photos    []domain.Photo
}

func newProc() *proc { return &proc{attempts: map[string]int{}} }

func (p *proc) try(kind string) error {
	p.attempts[kind]++
	if p.err != nil && (p.failFirst == 0 || p.attempts[kind] <= p.failFirst) {
		return p.err
	}
	return nil
}

func (p *proc) SaveGyroscope(_ context.Context, g *domain.Gyroscope) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.try("gyroscope"); err != nil {
		return err
	}
	p.gyros = append(p.gyros, *g)
	return nil
}

func (p *proc) SaveGPS(_ context.Context, g *domain.GPS) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.try("gps"); err != nil {
		return err
	}
	p.gpss = append(p.gpss, *g)
	return nil
}

func (p *proc) SavePhoto(_ context.Context, ph *domain.Photo) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.try("photo"); err != nil {
		return err
	}
	p.photos = append(p.photos, *ph)
	return nil
}

func (p *proc) count(kind string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.attempts[kind]
}

type env struct {
	srv *natsutil.Server
	js  jetstream.JetStream
	pub *natsq.Publisher
	p   *proc
}

func setup(t *testing.T, p *proc) *env {
	t.Helper()
	srv := natsutil.Start(t)
	nc, err := nats.Connect(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	if err := natsq.SetupStreams(context.Background(), js); err != nil {
		t.Fatal(err)
	}
	w := natsq.NewWorker(js, p, natsq.WorkerConfig{
		Workers: 1, Backoff: []time.Duration{20 * time.Millisecond, 20 * time.Millisecond}, AckWait: 5 * time.Second,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := w.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Stop)
	return &env{srv: srv, js: js, pub: natsq.NewPublisher(js), p: p}
}

var ts = time.Date(2026, 3, 1, 12, 0, 0, 123456789, time.UTC)

func (e *env) dlq(t *testing.T, subject string) *jetstream.RawStreamMsg {
	t.Helper()
	stream, err := e.js.Stream(context.Background(), natsq.DLQStream)
	if err != nil {
		t.Fatal(err)
	}
	var msg *jetstream.RawStreamMsg
	natsutil.Eventually(t, 3*time.Second, "message in DLQ "+subject, func() bool {
		msg, err = stream.GetLastMsgForSubject(context.Background(), subject)
		return err == nil
	})
	return msg
}

func (e *env) dlqEmpty(subject string) bool {
	stream, _ := e.js.Stream(context.Background(), natsq.DLQStream)
	_, err := stream.GetLastMsgForSubject(context.Background(), subject)
	return err != nil
}

func TestDeadLetter(t *testing.T) {
	p := newProc()
	p.err = errors.New("connection refused")
	e := setup(t, p)

	if err := e.pub.PublishGyroscope(context.Background(), domain.Gyroscope{DeviceID: "dev-9", X: 1, Timestamp: ts}); err != nil {
		t.Fatal(err)
	}
	dead := e.dlq(t, "dlq.telemetry.gyroscope")

	time.Sleep(300 * time.Millisecond)
	if n := p.count("gyroscope"); n != 3 {
		t.Fatalf("attempts = %d, want 3", n)
	}
	if dead.Header.Get("X-Attempts") != "3" || dead.Header.Get("X-Error") != "connection refused" || dead.Header.Get("X-Original-Subject") != "telemetry.gyroscope" {
		t.Fatalf("headers: %v", dead.Header)
	}
	var original struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal(dead.Data, &original); err != nil || original.DeviceID != "dev-9" {
		t.Fatalf("payload: %s", dead.Data)
	}
}
