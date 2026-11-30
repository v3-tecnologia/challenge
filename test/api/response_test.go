package api_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"telemetry/internal/domain"
)

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		retry  string
	}{
		{"unavailable", fmt.Errorf("publish: %w", domain.ErrUnavailable), 503, "5"},
		{"internal", errors.New("boom"), 500, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			e.pub.Err = tt.err
			rec := e.do("POST", "/telemetry/gps", `{"device_id":"d","latitude":1,"longitude":1,`+ts+`}`)
			if rec.Code != tt.status || rec.Header().Get("Retry-After") != tt.retry {
				t.Fatalf("status=%d retry=%q", rec.Code, rec.Header().Get("Retry-After"))
			}
			if strings.Contains(rec.Body.String(), "boom") {
				t.Fatal("internal error leaked to client")
			}
		})
	}
}

func TestBodyTooLarge(t *testing.T) {
	e := newEnv()
	body := `{"device_id":"` + strings.Repeat("a", 9<<20) + `"}`
	if rec := e.do("POST", "/telemetry/gps", body); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", rec.Code)
	}
}
