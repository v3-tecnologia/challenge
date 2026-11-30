package face_test

import (
	"context"
	"testing"
	"time"

	"telemetry/internal/adapter/face"
	"telemetry/internal/domain"
)

func img(k string) domain.FaceImage { return domain.FaceImage{Key: k, Data: []byte(k)} }

type counting struct {
	calls int
	err   error
}

func (c *counting) Compare(context.Context, domain.FaceImage, domain.FaceImage) (domain.FaceComparison, error) {
	c.calls++
	return domain.FaceComparison{SourceHasFace: true, Similarity: 88}, c.err
}

func TestCacheHit(t *testing.T) {
	inner := &counting{}
	c := face.NewCache(inner, time.Hour, 10)
	ctx := context.Background()

	first, _ := c.Compare(ctx, img("a"), img("b"))
	second, _ := c.Compare(ctx, img("a"), img("b"))
	if inner.calls != 1 || first.Cached || !second.Cached || second.Similarity != 88 {
		t.Fatalf("calls=%d first=%+v second=%+v", inner.calls, first, second)
	}
	c.Compare(ctx, img("a"), img("c"))
	c.Compare(ctx, img("b"), img("a"))
	if inner.calls != 3 {
		t.Fatalf("calls = %d", inner.calls)
	}
}
