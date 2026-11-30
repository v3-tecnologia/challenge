package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"telemetry/internal/domain"
	"telemetry/internal/usecase"
	"telemetry/test/fake"
)

var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}

func f(v float64) *float64 { return &v }

type env struct {
	ingest *usecase.IngestService
	svc    *usecase.TelemetryService
	st     *fake.Store
	files  *fake.Storage
	pub    *fake.InlinePublisher
}

func setup() *env {
	st := &fake.Store{}
	files := fake.NewStorage()
	svc := usecase.NewTelemetryService(st.Gyroscope(), st.GPS(), st.Photo(), files)
	pub := &fake.InlinePublisher{Target: svc}
	return &env{ingest: usecase.NewIngestService(pub, files), svc: svc, st: st, files: files, pub: pub}
}

func TestIngest(t *testing.T) {
	now := time.Now()
	ctx := context.Background()
	tests := []struct {
		name string
		call func(*usecase.IngestService) error
		ok   bool
	}{
		{"gyroscope ok", func(s *usecase.IngestService) error {
			return s.IngestGyroscope(ctx, usecase.GyroscopeInput{DeviceID: "d", X: f(0), Y: f(1), Z: f(2), Timestamp: &now})
		}, true},
		{"gyroscope missing z", func(s *usecase.IngestService) error {
			return s.IngestGyroscope(ctx, usecase.GyroscopeInput{DeviceID: "d", X: f(0), Y: f(1), Timestamp: &now})
		}, false},
		{"gyroscope missing device", func(s *usecase.IngestService) error {
			return s.IngestGyroscope(ctx, usecase.GyroscopeInput{X: f(0), Y: f(1), Z: f(2), Timestamp: &now})
		}, false},
		{"gps ok", func(s *usecase.IngestService) error {
			return s.IngestGPS(ctx, usecase.GPSInput{DeviceID: "d", Latitude: f(-23.5), Longitude: f(-46.6), Timestamp: &now})
		}, true},
		{"gps latitude out of range", func(s *usecase.IngestService) error {
			return s.IngestGPS(ctx, usecase.GPSInput{DeviceID: "d", Latitude: f(91), Longitude: f(0), Timestamp: &now})
		}, false},
		{"gps longitude out of range", func(s *usecase.IngestService) error {
			return s.IngestGPS(ctx, usecase.GPSInput{DeviceID: "d", Latitude: f(0), Longitude: f(181), Timestamp: &now})
		}, false},
		{"gps missing timestamp", func(s *usecase.IngestService) error {
			return s.IngestGPS(ctx, usecase.GPSInput{DeviceID: "d", Latitude: f(0), Longitude: f(0)})
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := setup()
			err := tt.call(e.ingest)
			if tt.ok && (err != nil || e.pub.Count != 1) {
				t.Fatalf("err=%v published=%d", err, e.pub.Count)
			}
			if !tt.ok && (!errors.Is(err, domain.ErrValidation) || e.pub.Count != 0) {
				t.Fatalf("err=%v published=%d", err, e.pub.Count)
			}
		})
	}
}

func TestIngestPhoto(t *testing.T) {
	now := time.Now()
	e := setup()
	if err := e.ingest.IngestPhoto(context.Background(), usecase.PhotoInput{DeviceID: "d", Data: jpeg, Timestamp: &now}); err != nil {
		t.Fatal(err)
	}
	p := e.st.Pics[0]
	if p.ContentType != domain.ContentTypeJPEG || p.Size != int64(len(jpeg)) || !bytes.Equal(e.files.Files[p.StorageKey], jpeg) {
		t.Fatalf("got %+v", p)
	}

	for name, data := range map[string][]byte{
		"empty":        nil,
		"not an image": []byte("just text"),
		"too large":    append([]byte{0xFF, 0xD8, 0xFF}, make([]byte, usecase.MaxPhotoSize)...),
	} {
		e := setup()
		err := e.ingest.IngestPhoto(context.Background(), usecase.PhotoInput{DeviceID: "d", Data: data, Timestamp: &now})
		if !errors.Is(err, domain.ErrValidation) || len(e.files.Files) != 0 || e.pub.Count != 0 {
			t.Errorf("%s: err=%v files=%d published=%d", name, err, len(e.files.Files), e.pub.Count)
		}
	}
}

func TestInfraErrors(t *testing.T) {
	now := time.Now()
	gps := usecase.GPSInput{DeviceID: "d", Latitude: f(0), Longitude: f(0), Timestamp: &now}

	e := setup()
	e.pub.Err = domain.ErrUnavailable
	if err := e.ingest.IngestGPS(context.Background(), gps); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("publisher error: %v", err)
	}

	e = setup()
	e.files.Err = errors.New("write failed")
	if err := e.ingest.IngestPhoto(context.Background(), usecase.PhotoInput{DeviceID: "d", Data: jpeg, Timestamp: &now}); err == nil || e.pub.Count != 0 {
		t.Fatalf("err=%v published=%d", err, e.pub.Count)
	}
}
