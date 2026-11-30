package domain

import "time"

const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

type Filter struct {
	DeviceID string
	From, To *time.Time
	Limit    int
}

func (f Filter) Normalize() (Filter, error) {
	var problems []string
	if f.Limit < 0 {
		problems = append(problems, "limit must not be negative")
	}
	if f.Limit == 0 {
		f.Limit = DefaultLimit
	}
	if f.Limit > MaxLimit {
		f.Limit = MaxLimit
	}
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		problems = append(problems, "from must be before to")
	}
	if len(problems) > 0 {
		return Filter{}, &ValidationError{Problems: problems}
	}
	return f, nil
}
