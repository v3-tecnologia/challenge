package api_test

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPhotoRoundTrip(t *testing.T) {
	e := newEnv()
	if rec := e.do("POST", "/telemetry/photo", `{"device_id":"d","photo":"`+jpegB64+`",`+ts+`}`); rec.Code != 202 {
		t.Fatalf("post: %d %s", rec.Code, rec.Body)
	}

	list := e.do("GET", "/telemetry/photo?device_id=d", "")
	var photos []struct {
		ID          int64  `json:"id"`
		ContentType string `json:"content_type"`
	}
	json.Unmarshal(list.Body.Bytes(), &photos)
	if len(photos) != 1 || photos[0].ContentType != "image/jpeg" {
		t.Fatalf("list: %s", list.Body)
	}

	img := e.do("GET", "/telemetry/photo/1", "")
	if img.Code != 200 || img.Header().Get("Content-Type") != "image/jpeg" || !bytes.Equal(img.Body.Bytes(), jpeg) {
		t.Fatalf("get: %d %q", img.Code, img.Header().Get("Content-Type"))
	}
	for path, want := range map[string]int{"/telemetry/photo/99": 404, "/telemetry/photo/abc": 400} {
		if rec := e.do("GET", path, ""); rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}
