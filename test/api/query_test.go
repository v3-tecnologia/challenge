package api_test

import (
	"encoding/json"
	"testing"
)

func TestListFilters(t *testing.T) {
	e := newEnv()
	for _, ts := range []string{"10:00:00", "10:01:00", "10:02:00"} {
		e.do("POST", "/telemetry/gps", `{"device_id":"a","latitude":1,"longitude":1,"timestamp":"2026-01-01T`+ts+`Z"}`)
	}
	e.do("POST", "/telemetry/gps", `{"device_id":"b","latitude":1,"longitude":1,"timestamp":"2026-01-01T10:00:00Z"}`)

	count := func(query string) (int, int) {
		rec := e.do("GET", "/telemetry/gps"+query, "")
		var out []map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, len(out)
	}
	tests := []struct {
		query string
		code  int
		n     int
	}{
		{"", 200, 4},
		{"?device_id=a", 200, 3},
		{"?device_id=a&from=2026-01-01T10:01:00Z", 200, 2},
		{"?device_id=a&to=2026-01-01T10:00:30Z", 200, 1},
		{"?limit=2", 200, 2},
		{"?limit=abc", 400, 0},
		{"?from=ontem", 400, 0},
		{"?limit=-1", 400, 0},
		{"?from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z", 400, 0},
	}
	for _, tt := range tests {
		if code, n := count(tt.query); code != tt.code || n != tt.n {
			t.Errorf("%q: status=%d n=%d, want %d/%d", tt.query, code, n, tt.code, tt.n)
		}
	}
}
