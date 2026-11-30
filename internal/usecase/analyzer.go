package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"telemetry/internal/domain"
)

type AnalyzerConfig struct {
	SimilarityThreshold float64
	MaxReferences       int
}

type PhotoAnalyzer struct {
	photos  PhotoRepository
	storage PhotoStorage
	faces   FaceComparator
	cfg     AnalyzerConfig
	log     *slog.Logger
}

func NewPhotoAnalyzer(photos PhotoRepository, storage PhotoStorage, faces FaceComparator, cfg AnalyzerConfig, log *slog.Logger) *PhotoAnalyzer {
	return &PhotoAnalyzer{photos: photos, storage: storage, faces: faces, cfg: cfg, log: log}
}

func (a *PhotoAnalyzer) Analyze(ctx context.Context, photo *domain.Photo) error {
	start := time.Now()
	log := a.log.With("photo_id", photo.ID, "device_id", photo.DeviceID)
	log.Info("photo analysis started", "threshold", a.cfg.SimilarityThreshold, "max_references", a.cfg.MaxReferences)

	result, err := a.analyze(ctx, photo, log)
	if err != nil {
		log.Error("photo analysis failed", "err", err)
		result = domain.PhotoAnalysis{Status: domain.AnalysisUnavailable}
	}
	photo.Analysis = result
	if saveErr := a.photos.SaveAnalysis(ctx, photo.ID, result); err == nil {
		err = saveErr
	}
	if err == nil {
		log.Info("photo analysis finished", "status", result.Status, "recognized", result.Recognized,
			"similarity", result.Similarity, "matched_photo_id", result.MatchedPhotoID, "duration_ms", time.Since(start).Milliseconds())
	}
	return err
}

func (a *PhotoAnalyzer) analyze(ctx context.Context, photo *domain.Photo, log *slog.Logger) (domain.PhotoAnalysis, error) {
	refs, err := a.references(ctx, photo)
	if err != nil {
		return domain.PhotoAnalysis{}, err
	}
	noReference := domain.PhotoAnalysis{Status: domain.AnalysisNoReference, Recognized: ptr(false)}
	if len(refs) == 0 {
		return noReference, nil
	}
	source, err := a.storage.Load(ctx, photo.StorageKey)
	if err != nil {
		return domain.PhotoAnalysis{}, err
	}

	var best float64
	compared := 0
	for _, ref := range refs {
		data, err := a.storage.Load(ctx, ref.StorageKey)
		if errors.Is(err, domain.ErrNotFound) {
			log.Warn("reference image missing, skipping", "reference_photo_id", ref.ID)
			continue
		}
		if err != nil {
			return domain.PhotoAnalysis{}, err
		}
		cmp, err := a.faces.Compare(ctx, domain.FaceImage{Key: photo.StorageKey, Data: source}, domain.FaceImage{Key: ref.StorageKey, Data: data})
		if err != nil {
			return domain.PhotoAnalysis{}, err
		}
		compared++
		log.Info("comparison done", "reference_photo_id", ref.ID, "source_has_face", cmp.SourceHasFace,
			"similarity", cmp.Similarity, "cache_hit", cmp.Cached)

		if !cmp.SourceHasFace {
			return domain.PhotoAnalysis{Status: domain.AnalysisNoFace, Recognized: ptr(false)}, nil
		}
		best = max(best, cmp.Similarity)
		if cmp.Similarity >= a.cfg.SimilarityThreshold {
			return domain.PhotoAnalysis{Status: domain.AnalysisAnalyzed, Recognized: ptr(true), Similarity: &cmp.Similarity, MatchedPhotoID: &ref.ID}, nil
		}
	}
	if compared == 0 {
		return noReference, nil
	}
	return domain.PhotoAnalysis{Status: domain.AnalysisAnalyzed, Recognized: ptr(false), Similarity: &best}, nil
}

func (a *PhotoAnalyzer) references(ctx context.Context, photo *domain.Photo) ([]domain.Photo, error) {
	candidates, err := a.photos.List(ctx, domain.Filter{DeviceID: photo.DeviceID, To: &photo.Timestamp, Limit: a.cfg.MaxReferences + 1})
	if err != nil {
		return nil, err
	}
	refs := make([]domain.Photo, 0, len(candidates))
	for _, c := range candidates {
		if c.ID != photo.ID && len(refs) < a.cfg.MaxReferences {
			refs = append(refs, c)
		}
	}
	return refs, nil
}

func ptr[T any](v T) *T { return &v }
