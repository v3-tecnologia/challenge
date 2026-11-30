package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"telemetry/internal/domain"
	"telemetry/internal/usecase"
)

func TestSaveTwice(t *testing.T) {
	now := time.Now()
	e := setup()
	in := usecase.GyroscopeInput{DeviceID: "d", X: f(1), Y: f(2), Z: f(3), Timestamp: &now}
	for i := 0; i < 2; i++ {
		if err := e.ingest.IngestGyroscope(context.Background(), in); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.st.Gyros) != 1 {
		t.Fatalf("rows = %d", len(e.st.Gyros))
	}
}

func TestList(t *testing.T) {
	ctx := context.Background()
	e := setup()
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	for i, dev := range []string{"a", "a", "a", "b"} {
		ts := base.Add(time.Duration(i) * time.Minute)
		if err := e.ingest.IngestGPS(ctx, usecase.GPSInput{DeviceID: dev, Latitude: f(1), Longitude: f(1), Timestamp: &ts}); err != nil {
			t.Fatal(err)
		}
	}

	onlyA, _ := e.svc.ListGPS(ctx, domain.Filter{DeviceID: "a"})
	if len(onlyA) != 3 || !onlyA[0].Timestamp.After(onlyA[1].Timestamp) {
		t.Fatalf("got %+v", onlyA)
	}
	from := base.Add(time.Minute)
	if got, _ := e.svc.ListGPS(ctx, domain.Filter{DeviceID: "a", From: &from}); len(got) != 2 {
		t.Fatalf("from: %d", len(got))
	}
	if got, _ := e.svc.ListGPS(ctx, domain.Filter{Limit: 2}); len(got) != 2 {
		t.Fatalf("limit: %d", len(got))
	}
	if _, err := e.svc.ListGPS(ctx, domain.Filter{Limit: -5}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("bad filter: %v", err)
	}
	if got, err := e.svc.ListGyroscope(ctx, domain.Filter{}); err != nil || len(got) != 0 {
		t.Fatalf("gyroscope: %v %d", err, len(got))
	}
}

func TestGetPhotoContent(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	e := setup()
	if _, _, err := e.svc.GetPhotoContent(ctx, 42); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	if err := e.ingest.IngestPhoto(ctx, usecase.PhotoInput{DeviceID: "d", Data: jpeg, Timestamp: &now}); err != nil {
		t.Fatal(err)
	}
	p, data, err := e.svc.GetPhotoContent(ctx, e.st.Pics[0].ID)
	if err != nil || !bytes.Equal(data, jpeg) || p.DeviceID != "d" {
		t.Fatalf("got %v %v %v", p, data, err)
	}
}
