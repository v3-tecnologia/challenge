package usecase

import (
	"context"
	"fmt"

	"telemetry/internal/domain"
)

type Analyzer interface {
	Analyze(ctx context.Context, photo *domain.Photo) error
}

type TelemetryService struct {
	gyro     GyroscopeRepository
	gps      GPSRepository
	photo    PhotoRepository
	storage  PhotoStorage
	analyzer Analyzer
}

type Option func(*TelemetryService)

func WithAnalyzer(a Analyzer) Option { return func(s *TelemetryService) { s.analyzer = a } }

func NewTelemetryService(g GyroscopeRepository, p GPSRepository, ph PhotoRepository, st PhotoStorage, opts ...Option) *TelemetryService {
	s := &TelemetryService{gyro: g, gps: p, photo: ph, storage: st}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *TelemetryService) SaveGyroscope(ctx context.Context, g *domain.Gyroscope) error {
	return s.gyro.Save(ctx, g)
}

func (s *TelemetryService) SaveGPS(ctx context.Context, g *domain.GPS) error {
	return s.gps.Save(ctx, g)
}

func (s *TelemetryService) SavePhoto(ctx context.Context, p *domain.Photo) error {
	if err := s.photo.Save(ctx, p); err != nil {
		return err
	}
	if s.analyzer == nil {
		return nil
	}
	if err := s.analyzer.Analyze(ctx, p); err != nil {
		return fmt.Errorf("analyze photo %d: %w", p.ID, err)
	}
	return nil
}

func list[T any](ctx context.Context, f domain.Filter, query func(context.Context, domain.Filter) ([]T, error)) ([]T, error) {
	f, err := f.Normalize()
	if err != nil {
		return nil, err
	}
	return query(ctx, f)
}

func (s *TelemetryService) ListGyroscope(ctx context.Context, f domain.Filter) ([]domain.Gyroscope, error) {
	return list(ctx, f, s.gyro.List)
}

func (s *TelemetryService) ListGPS(ctx context.Context, f domain.Filter) ([]domain.GPS, error) {
	return list(ctx, f, s.gps.List)
}

func (s *TelemetryService) ListPhotos(ctx context.Context, f domain.Filter) ([]domain.Photo, error) {
	return list(ctx, f, s.photo.List)
}

func (s *TelemetryService) GetPhotoContent(ctx context.Context, id int64) (*domain.Photo, []byte, error) {
	p, err := s.photo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	data, err := s.storage.Load(ctx, p.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return p, data, nil
}
