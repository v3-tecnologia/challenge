package domain_test

import (
	"testing"

	"telemetry/internal/domain"
)

func TestDetectImage(t *testing.T) {
	tests := []struct {
		data []byte
		want string
	}{
		{[]byte{0xFF, 0xD8, 0xFF, 0xE0}, domain.ContentTypeJPEG},
		{[]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0}, domain.ContentTypePNG},
		{[]byte("hello"), ""},
		{nil, ""},
	}
	for _, tt := range tests {
		if got := domain.DetectImageType(tt.data); got != tt.want {
			t.Errorf("DetectImageType(%q) = %q, want %q", tt.data, got, tt.want)
		}
	}
}
