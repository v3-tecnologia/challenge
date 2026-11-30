package api

import (
	"net/http"
	"strconv"
	"time"

	"telemetry/internal/domain"
)

func parseFilter(r *http.Request) (domain.Filter, error) {
	q := r.URL.Query()
	f := domain.Filter{DeviceID: q.Get("device_id")}
	var problems []string

	parseTime := func(name string) *time.Time {
		raw := q.Get(name)
		if raw == "" {
			return nil
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			problems = append(problems, name+" must be an RFC3339 timestamp")
			return nil
		}
		return &t
	}
	f.From = parseTime("from")
	f.To = parseTime("to")

	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			problems = append(problems, "limit must be an integer")
		}
		f.Limit = n
	}
	if len(problems) > 0 {
		return f, &domain.ValidationError{Problems: problems}
	}
	return f, nil
}
