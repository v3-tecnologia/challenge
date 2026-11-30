package face_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rekognition"
	"github.com/aws/aws-sdk-go-v2/service/rekognition/types"

	"telemetry/internal/adapter/face"
)

type fakeAWS struct {
	out *rekognition.CompareFacesOutput
	err error
	in  *rekognition.CompareFacesInput
}

func (f *fakeAWS) CompareFaces(_ context.Context, in *rekognition.CompareFacesInput, _ ...func(*rekognition.Options)) (*rekognition.CompareFacesOutput, error) {
	f.in = in
	return f.out, f.err
}

func TestRekognition(t *testing.T) {
	ctx := context.Background()

	api := &fakeAWS{out: &rekognition.CompareFacesOutput{FaceMatches: []types.CompareFacesMatch{
		{Similarity: aws.Float32(71)}, {Similarity: aws.Float32(96.5)}, {},
	}}}
	got, err := face.NewRekognition(api, 90).Compare(ctx, img("a"), img("b"))
	if err != nil || !got.SourceHasFace || got.Similarity != 96.5 {
		t.Fatalf("got %+v %v", got, err)
	}
	if string(api.in.SourceImage.Bytes) != "a" || string(api.in.TargetImage.Bytes) != "b" || *api.in.SimilarityThreshold != 90 {
		t.Fatalf("request = %+v", api.in)
	}

	api = &fakeAWS{out: &rekognition.CompareFacesOutput{}}
	if got, _ := face.NewRekognition(api, 90).Compare(ctx, img("a"), img("b")); !got.SourceHasFace || got.Similarity != 0 {
		t.Fatalf("no match: %+v", got)
	}

	api = &fakeAWS{err: &types.InvalidParameterException{Message: aws.String("There are no faces in the image. Should be at least 1.")}}
	if got, err := face.NewRekognition(api, 90).Compare(ctx, img("a"), img("b")); err != nil || got.SourceHasFace {
		t.Fatalf("no face: %+v %v", got, err)
	}

	boom := errors.New("throttled")
	api = &fakeAWS{err: boom}
	if _, err := face.NewRekognition(api, 90).Compare(ctx, img("a"), img("b")); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}
