package api

import (
	"time"

	"telemetry/internal/domain"
	"telemetry/internal/usecase"
)

type gyroscopeRequest struct {
	DeviceID  string     `json:"device_id"`
	X         *float64   `json:"x"`
	Y         *float64   `json:"y"`
	Z         *float64   `json:"z"`
	Timestamp *time.Time `json:"timestamp"`
}

func (r gyroscopeRequest) toInput() usecase.GyroscopeInput {
	return usecase.GyroscopeInput{DeviceID: r.DeviceID, X: r.X, Y: r.Y, Z: r.Z, Timestamp: r.Timestamp}
}

type gpsRequest struct {
	DeviceID  string     `json:"device_id"`
	Latitude  *float64   `json:"latitude"`
	Longitude *float64   `json:"longitude"`
	Timestamp *time.Time `json:"timestamp"`
}

func (r gpsRequest) toInput() usecase.GPSInput {
	return usecase.GPSInput{DeviceID: r.DeviceID, Latitude: r.Latitude, Longitude: r.Longitude, Timestamp: r.Timestamp}
}

type photoRequest struct {
	DeviceID  string     `json:"device_id"`
	Photo     []byte     `json:"photo"`
	Timestamp *time.Time `json:"timestamp"`
}

func (r photoRequest) toInput() usecase.PhotoInput {
	return usecase.PhotoInput{DeviceID: r.DeviceID, Data: r.Photo, Timestamp: r.Timestamp}
}

type acceptedResponse struct {
	Status string `json:"status"`
}

type errorResponse struct {
	Error   string   `json:"error"`
	Details []string `json:"details,omitempty"`
}

type gyroscopeResponse struct {
	ID        int64     `json:"id"`
	DeviceID  string    `json:"device_id"`
	X         float64   `json:"x"`
	Y         float64   `json:"y"`
	Z         float64   `json:"z"`
	Timestamp time.Time `json:"timestamp"`
}

func newGyroscopeResponse(g domain.Gyroscope) gyroscopeResponse {
	return gyroscopeResponse{g.ID, g.DeviceID, g.X, g.Y, g.Z, g.Timestamp}
}

type gpsResponse struct {
	ID        int64     `json:"id"`
	DeviceID  string    `json:"device_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timestamp time.Time `json:"timestamp"`
}

func newGPSResponse(g domain.GPS) gpsResponse {
	return gpsResponse{g.ID, g.DeviceID, g.Latitude, g.Longitude, g.Timestamp}
}

type analysisResponse struct {
	Status         string   `json:"status"`
	Recognized     *bool    `json:"recognized"`
	Similarity     *float64 `json:"similarity"`
	MatchedPhotoID *int64   `json:"matched_photo_id"`
}

type photoResponse struct {
	ID          int64            `json:"id"`
	DeviceID    string           `json:"device_id"`
	ContentType string           `json:"content_type"`
	Size        int64            `json:"size"`
	Timestamp   time.Time        `json:"timestamp"`
	Analysis    analysisResponse `json:"analysis"`
}

func newPhotoResponse(p domain.Photo) photoResponse {
	a := p.Analysis
	status := string(a.Status)
	if status == "" {
		status = string(domain.AnalysisPending)
	}
	return photoResponse{p.ID, p.DeviceID, p.ContentType, p.Size, p.Timestamp,
		analysisResponse{status, a.Recognized, a.Similarity, a.MatchedPhotoID}}
}
