package domain

import "time"

type Gyroscope struct {
	ID        int64     `json:"-"`
	DeviceID  string    `json:"device_id"`
	X         float64   `json:"x"`
	Y         float64   `json:"y"`
	Z         float64   `json:"z"`
	Timestamp time.Time `json:"timestamp"`
}

type GPS struct {
	ID        int64     `json:"-"`
	DeviceID  string    `json:"device_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timestamp time.Time `json:"timestamp"`
}

type Photo struct {
	ID          int64         `json:"-"`
	DeviceID    string        `json:"device_id"`
	StorageKey  string        `json:"storage_key"`
	ContentType string        `json:"content_type"`
	Size        int64         `json:"size"`
	Timestamp   time.Time     `json:"timestamp"`
	Analysis    PhotoAnalysis `json:"-"`
}
