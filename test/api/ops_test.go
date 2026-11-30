package api_test

import (
	"strings"
	"testing"
)

func TestOpsEndpoints(t *testing.T) {
	e := newEnv()
	e.do("POST", "/telemetry/gps", `{"device_id":"d","latitude":1,"longitude":1,`+ts+`}`)

	for path, want := range map[string]string{
		"/healthz":      "",
		"/metrics":      "telemetry_http_requests_total",
		"/openapi.yaml": "openapi:",
		"/docs":         "swagger",
	} {
		rec := e.do("GET", path, "")
		if rec.Code != 200 || !strings.Contains(strings.ToLower(rec.Body.String()), want) {
			t.Errorf("%s: %d, missing %q", path, rec.Code, want)
		}
	}
	if rec := e.do("GET", "/healthz", ""); rec.Header().Get("X-Request-ID") == "" {
		t.Error("no request id")
	}
}
