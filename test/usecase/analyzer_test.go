package usecase_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"telemetry/internal/domain"
	"telemetry/internal/usecase"
	"telemetry/test/fake"
)

type fakeFaces struct {
	byTarget map[string]domain.FaceComparison
	err      error
	calls    []string
}

func (f *fakeFaces) Compare(_ context.Context, _, target domain.FaceImage) (domain.FaceComparison, error) {
	f.calls = append(f.calls, target.Key)
	if f.err != nil {
		return domain.FaceComparison{}, f.err
	}
	if r, ok := f.byTarget[target.Key]; ok {
		return r, nil
	}
	return domain.FaceComparison{SourceHasFace: true}, nil
}

type analyzerEnv struct {
	st       *fake.Store
	files    *fake.Storage
	faces    *fakeFaces
	analyzer *usecase.PhotoAnalyzer
}

func newAnalyzerEnv(maxRefs int) *analyzerEnv {
	e := &analyzerEnv{st: &fake.Store{}, files: fake.NewStorage(), faces: &fakeFaces{byTarget: map[string]domain.FaceComparison{}}}
	e.analyzer = usecase.NewPhotoAnalyzer(e.st.Photo(), e.files, e.faces,
		usecase.AnalyzerConfig{SimilarityThreshold: 90, MaxReferences: maxRefs}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return e
}

var t0 = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

func (e *analyzerEnv) seed(t *testing.T, device string, minute int, name string) *domain.Photo {
	t.Helper()
	key := "key-" + name
	if err := e.files.Save(context.Background(), key, []byte(name)); err != nil {
		t.Fatal(err)
	}
	p := &domain.Photo{DeviceID: device, StorageKey: key, ContentType: "image/jpeg", Timestamp: t0.Add(time.Duration(minute) * time.Minute)}
	if err := e.st.Photo().Save(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

func (e *analyzerEnv) stored(t *testing.T, id int64) domain.PhotoAnalysis {
	t.Helper()
	p, err := e.st.Photo().FindByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Analysis
}

func TestStopsAtFirstMatch(t *testing.T) {
	e := newAnalyzerEnv(5)
	e.seed(t, "d", 0, "oldest")
	middle := e.seed(t, "d", 1, "middle")
	newest := e.seed(t, "d", 2, "newest")
	current := e.seed(t, "d", 3, "current")
	e.faces.byTarget[middle.StorageKey] = domain.FaceComparison{SourceHasFace: true, Similarity: 97.5}

	if err := e.analyzer.Analyze(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	a := e.stored(t, current.ID)
	if !*a.Recognized || *a.Similarity != 97.5 || *a.MatchedPhotoID != middle.ID {
		t.Fatalf("got %+v", a)
	}
	if len(e.faces.calls) != 2 || e.faces.calls[0] != newest.StorageKey || e.faces.calls[1] != middle.StorageKey {
		t.Fatalf("calls = %v", e.faces.calls)
	}
}

func TestReferenceSelection(t *testing.T) {
	e := newAnalyzerEnv(2)
	e.seed(t, "d", 0, "very-old")
	r1 := e.seed(t, "d", 1, "r1")
	r2 := e.seed(t, "d", 2, "r2")
	e.seed(t, "other-device", 3, "stranger")
	cur := e.seed(t, "d", 4, "cur")
	e.seed(t, "d", 9, "future")

	if err := e.analyzer.Analyze(context.Background(), cur); err != nil {
		t.Fatal(err)
	}
	if len(e.faces.calls) != 2 || e.faces.calls[0] != r2.StorageKey || e.faces.calls[1] != r1.StorageKey {
		t.Fatalf("calls = %v", e.faces.calls)
	}
}

func TestProviderFailure(t *testing.T) {
	e := newAnalyzerEnv(5)
	e.seed(t, "d", 0, "a")
	cur := e.seed(t, "d", 1, "cur")
	e.faces.err = errors.New("timeout")

	if err := e.analyzer.Analyze(context.Background(), cur); err == nil {
		t.Fatal("expected error")
	}
	if a := e.stored(t, cur.ID); a.Status != domain.AnalysisUnavailable || a.Recognized != nil {
		t.Fatalf("got %+v", a)
	}
}

func TestNoReference(t *testing.T) {
	e := newAnalyzerEnv(5)
	p := e.seed(t, "d", 0, "first")
	if err := e.analyzer.Analyze(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if a := e.stored(t, p.ID); a.Status != domain.AnalysisNoReference || *a.Recognized || len(e.faces.calls) != 0 {
		t.Fatalf("got %+v, calls %v", a, e.faces.calls)
	}
}

func TestNoMatch(t *testing.T) {
	e := newAnalyzerEnv(5)
	a1 := e.seed(t, "d", 0, "a")
	a2 := e.seed(t, "d", 1, "b")
	cur := e.seed(t, "d", 2, "cur")
	e.faces.byTarget[a1.StorageKey] = domain.FaceComparison{SourceHasFace: true, Similarity: 41}
	e.faces.byTarget[a2.StorageKey] = domain.FaceComparison{SourceHasFace: true, Similarity: 62}

	if err := e.analyzer.Analyze(context.Background(), cur); err != nil {
		t.Fatal(err)
	}
	if a := e.stored(t, cur.ID); *a.Recognized || *a.Similarity != 62 || a.MatchedPhotoID != nil {
		t.Fatalf("got %+v", a)
	}
}

func TestNoFace(t *testing.T) {
	e := newAnalyzerEnv(5)
	e.seed(t, "d", 0, "a")
	e.seed(t, "d", 1, "b")
	cur := e.seed(t, "d", 2, "cur")
	e.faces.byTarget["key-b"] = domain.FaceComparison{SourceHasFace: false}

	if err := e.analyzer.Analyze(context.Background(), cur); err != nil {
		t.Fatal(err)
	}
	if a := e.stored(t, cur.ID); a.Status != domain.AnalysisNoFace || len(e.faces.calls) != 1 {
		t.Fatalf("got %+v calls=%v", a, e.faces.calls)
	}
}

func TestSavePhotoReportsAnalysisFailure(t *testing.T) {
	ctx := context.Background()
	e := newAnalyzerEnv(5)
	svc := usecase.NewTelemetryService(e.st.Gyroscope(), e.st.GPS(), e.st.Photo(), e.files, usecase.WithAnalyzer(e.analyzer))
	e.files.Save(ctx, "k1", []byte("one"))
	e.faces.err = errors.New("timeout")

	first := domain.Photo{DeviceID: "d", StorageKey: "k1", ContentType: "image/jpeg", Timestamp: t0}
	if err := svc.SavePhoto(ctx, &first); err != nil {
		t.Fatalf("first photo has nothing to compare: %v", err)
	}
	e.files.Save(ctx, "k2", []byte("two"))
	second := domain.Photo{DeviceID: "d", StorageKey: "k2", ContentType: "image/jpeg", Timestamp: t0.Add(time.Minute)}
	if err := svc.SavePhoto(ctx, &second); err == nil || second.ID == 0 {
		t.Fatalf("err=%v id=%d: photo should be stored and the error returned for retry", err, second.ID)
	}
}
