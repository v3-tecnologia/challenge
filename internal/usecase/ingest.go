package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"

	"telemetry/internal/domain"
)

const MaxPhotoSize = 5 << 20

type GyroscopeInput struct {
	DeviceID  string
	X, Y, Z   *float64
	Timestamp *time.Time
}

type GPSInput struct {
	DeviceID            string
	Latitude, Longitude *float64
	Timestamp           *time.Time
}

type PhotoInput struct {
	DeviceID  string
	Data      []byte
	Timestamp *time.Time
}

type IngestService struct {
	pub     Publisher
	storage PhotoStorage
}

func NewIngestService(pub Publisher, storage PhotoStorage) *IngestService {
	return &IngestService{pub: pub, storage: storage}
}

func (s *IngestService) IngestGyroscope(ctx context.Context, in GyroscopeInput) error {
	g, err := newGyroscope(in)
	if err != nil {
		return err
	}
	return s.pub.PublishGyroscope(ctx, *g)
}

func (s *IngestService) IngestGPS(ctx context.Context, in GPSInput) error {
	g, err := newGPS(in)
	if err != nil {
		return err
	}
	return s.pub.PublishGPS(ctx, *g)
}

func (s *IngestService) IngestPhoto(ctx context.Context, in PhotoInput) error {
	p, err := newPhoto(in)
	if err != nil {
		return err
	}
	if err := s.storage.Save(ctx, p.StorageKey, in.Data); err != nil {
		return err
	}
	return s.pub.PublishPhoto(ctx, *p)
}

func common(problems *[]string, deviceID string, ts *time.Time) {
	if strings.TrimSpace(deviceID) == "" {
		*problems = append(*problems, "device_id is required")
	}
	if ts == nil || ts.IsZero() {
		*problems = append(*problems, "timestamp is required")
	}
}

func finite(problems *[]string, name string, v *float64) {
	if v == nil {
		*problems = append(*problems, name+" is required")
	} else if math.IsNaN(*v) || math.IsInf(*v, 0) {
		*problems = append(*problems, name+" must be a finite number")
	}
}

func newGyroscope(in GyroscopeInput) (*domain.Gyroscope, error) {
	var p []string
	common(&p, in.DeviceID, in.Timestamp)
	finite(&p, "x", in.X)
	finite(&p, "y", in.Y)
	finite(&p, "z", in.Z)
	if len(p) > 0 {
		return nil, &domain.ValidationError{Problems: p}
	}
	return &domain.Gyroscope{DeviceID: in.DeviceID, X: *in.X, Y: *in.Y, Z: *in.Z, Timestamp: *in.Timestamp}, nil
}

func newGPS(in GPSInput) (*domain.GPS, error) {
	var p []string
	common(&p, in.DeviceID, in.Timestamp)
	finite(&p, "latitude", in.Latitude)
	finite(&p, "longitude", in.Longitude)
	if in.Latitude != nil && (*in.Latitude < -90 || *in.Latitude > 90) {
		p = append(p, "latitude must be between -90 and 90")
	}
	if in.Longitude != nil && (*in.Longitude < -180 || *in.Longitude > 180) {
		p = append(p, "longitude must be between -180 and 180")
	}
	if len(p) > 0 {
		return nil, &domain.ValidationError{Problems: p}
	}
	return &domain.GPS{DeviceID: in.DeviceID, Latitude: *in.Latitude, Longitude: *in.Longitude, Timestamp: *in.Timestamp}, nil
}

func newPhoto(in PhotoInput) (*domain.Photo, error) {
	var p []string
	common(&p, in.DeviceID, in.Timestamp)
	contentType := ""
	switch {
	case len(in.Data) == 0:
		p = append(p, "photo is required")
	case len(in.Data) > MaxPhotoSize:
		p = append(p, fmt.Sprintf("photo must be at most %d bytes", MaxPhotoSize))
	default:
		if contentType = domain.DetectImageType(in.Data); contentType == "" {
			p = append(p, "photo must be a JPEG or PNG image")
		}
	}
	if len(p) > 0 {
		return nil, &domain.ValidationError{Problems: p}
	}
	sum := sha256.Sum256(in.Data)
	name := hex.EncodeToString(sum[:])
	return &domain.Photo{
		DeviceID:    in.DeviceID,
		StorageKey:  name[:2] + "/" + name,
		ContentType: contentType,
		Size:        int64(len(in.Data)),
		Timestamp:   *in.Timestamp,
	}, nil
}
