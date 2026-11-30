package domain

type AnalysisStatus string

const (
	AnalysisPending     AnalysisStatus = "pending"
	AnalysisAnalyzed    AnalysisStatus = "analyzed"
	AnalysisNoFace      AnalysisStatus = "no_face"
	AnalysisNoReference AnalysisStatus = "no_reference"
	AnalysisUnavailable AnalysisStatus = "unavailable"
)

type PhotoAnalysis struct {
	Status         AnalysisStatus
	Recognized     *bool
	Similarity     *float64
	MatchedPhotoID *int64
}

type FaceImage struct {
	Key  string
	Data []byte
}

type FaceComparison struct {
	SourceHasFace bool
	Similarity    float64
	Cached        bool
}
