package usecase

import (
	"context"

	"telemetry/internal/domain"
)

type GyroscopeRepository interface {
	Save(ctx context.Context, g *domain.Gyroscope) error
	List(ctx context.Context, f domain.Filter) ([]domain.Gyroscope, error)
}

type GPSRepository interface {
	Save(ctx context.Context, g *domain.GPS) error
	List(ctx context.Context, f domain.Filter) ([]domain.GPS, error)
}

type PhotoRepository interface {
	Save(ctx context.Context, p *domain.Photo) error
	FindByID(ctx context.Context, id int64) (*domain.Photo, error)
	List(ctx context.Context, f domain.Filter) ([]domain.Photo, error)
	SaveAnalysis(ctx context.Context, id int64, a domain.PhotoAnalysis) error
}

type PhotoStorage interface {
	Save(ctx context.Context, key string, data []byte) error
	Load(ctx context.Context, key string) ([]byte, error)
}

type FaceComparator interface {
	Compare(ctx context.Context, source, target domain.FaceImage) (domain.FaceComparison, error)
}

type Publisher interface {
	PublishGyroscope(ctx context.Context, g domain.Gyroscope) error
	PublishGPS(ctx context.Context, g domain.GPS) error
	PublishPhoto(ctx context.Context, p domain.Photo) error
}
