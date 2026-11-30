package face

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rekognition"
	"github.com/aws/aws-sdk-go-v2/service/rekognition/types"

	"telemetry/internal/domain"
)

type RekognitionAPI interface {
	CompareFaces(ctx context.Context, in *rekognition.CompareFacesInput, optFns ...func(*rekognition.Options)) (*rekognition.CompareFacesOutput, error)
}

type Rekognition struct {
	client    RekognitionAPI
	threshold float32
}

func NewRekognition(client RekognitionAPI, similarityThreshold float64) *Rekognition {
	return &Rekognition{client: client, threshold: float32(similarityThreshold)}
}

func (r *Rekognition) Compare(ctx context.Context, source, target domain.FaceImage) (domain.FaceComparison, error) {
	out, err := r.client.CompareFaces(ctx, &rekognition.CompareFacesInput{
		SourceImage:         &types.Image{Bytes: source.Data},
		TargetImage:         &types.Image{Bytes: target.Data},
		SimilarityThreshold: aws.Float32(r.threshold),
	})
	if err != nil {
		var invalid *types.InvalidParameterException
		if errors.As(err, &invalid) && strings.Contains(strings.ToLower(invalid.ErrorMessage()), "no faces") {
			return domain.FaceComparison{SourceHasFace: false}, nil
		}
		return domain.FaceComparison{}, fmt.Errorf("rekognition compare faces: %w", err)
	}

	var best float64
	for _, m := range out.FaceMatches {
		if m.Similarity != nil && float64(*m.Similarity) > best {
			best = float64(*m.Similarity)
		}
	}
	return domain.FaceComparison{SourceHasFace: true, Similarity: best}, nil
}
