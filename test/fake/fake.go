package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"telemetry/internal/domain"
)

type Store struct {
	mu    sync.Mutex
	Gyros []domain.Gyroscope
	GPSs  []domain.GPS
	Pics  []domain.Photo
	Err   error
}

func (s *Store) Gyroscope() *GyroRepo { return &GyroRepo{s} }
func (s *Store) GPS() *GPSRepo        { return &GPSRepo{s} }
func (s *Store) Photo() *PhotoRepo    { return &PhotoRepo{s} }

type GyroRepo struct{ s *Store }
type GPSRepo struct{ s *Store }
type PhotoRepo struct{ s *Store }

func save[T any](s *Store, items *[]T, v *T, id *int64, same func(T) bool, idOf func(T) int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	for _, it := range *items {
		if same(it) {
			*id = idOf(it)
			return nil
		}
	}
	*id = int64(len(*items) + 1)
	*items = append(*items, *v)
	return nil
}

func find[T any](s *Store, items []T, f domain.Filter, meta func(T) (string, time.Time, int64)) ([]T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	out := []T{}
	for _, it := range items {
		dev, ts, _ := meta(it)
		if (f.DeviceID == "" || dev == f.DeviceID) && (f.From == nil || !ts.Before(*f.From)) && (f.To == nil || !ts.After(*f.To)) {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		_, ti, ii := meta(out[i])
		_, tj, ij := meta(out[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return ii > ij
	})
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (r *GyroRepo) Save(_ context.Context, g *domain.Gyroscope) error {
	return save(r.s, &r.s.Gyros, g, &g.ID,
		func(o domain.Gyroscope) bool { return o.DeviceID == g.DeviceID && o.Timestamp.Equal(g.Timestamp) },
		func(o domain.Gyroscope) int64 { return o.ID })
}

func (r *GyroRepo) List(_ context.Context, f domain.Filter) ([]domain.Gyroscope, error) {
	return find(r.s, r.s.Gyros, f, func(g domain.Gyroscope) (string, time.Time, int64) { return g.DeviceID, g.Timestamp, g.ID })
}

func (r *GPSRepo) Save(_ context.Context, g *domain.GPS) error {
	return save(r.s, &r.s.GPSs, g, &g.ID,
		func(o domain.GPS) bool { return o.DeviceID == g.DeviceID && o.Timestamp.Equal(g.Timestamp) },
		func(o domain.GPS) int64 { return o.ID })
}

func (r *GPSRepo) List(_ context.Context, f domain.Filter) ([]domain.GPS, error) {
	return find(r.s, r.s.GPSs, f, func(g domain.GPS) (string, time.Time, int64) { return g.DeviceID, g.Timestamp, g.ID })
}

func (r *PhotoRepo) Save(_ context.Context, p *domain.Photo) error {
	return save(r.s, &r.s.Pics, p, &p.ID,
		func(o domain.Photo) bool { return o.DeviceID == p.DeviceID && o.Timestamp.Equal(p.Timestamp) },
		func(o domain.Photo) int64 { return o.ID })
}

func (r *PhotoRepo) List(_ context.Context, f domain.Filter) ([]domain.Photo, error) {
	return find(r.s, r.s.Pics, f, func(p domain.Photo) (string, time.Time, int64) { return p.DeviceID, p.Timestamp, p.ID })
}

func (r *PhotoRepo) FindByID(_ context.Context, id int64) (*domain.Photo, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if r.s.Err != nil {
		return nil, r.s.Err
	}
	for _, p := range r.s.Pics {
		if p.ID == id {
			return &p, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *PhotoRepo) SaveAnalysis(_ context.Context, id int64, a domain.PhotoAnalysis) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for i := range r.s.Pics {
		if r.s.Pics[i].ID == id {
			r.s.Pics[i].Analysis = a
			return nil
		}
	}
	return domain.ErrNotFound
}

type Storage struct {
	mu    sync.Mutex
	Files map[string][]byte
	Err   error
}

func NewStorage() *Storage { return &Storage{Files: map[string][]byte{}} }

func (s *Storage) Save(_ context.Context, key string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	s.Files[key] = append([]byte(nil), data...)
	return nil
}

func (s *Storage) Load(_ context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	data, ok := s.Files[key]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return data, nil
}

type Processor interface {
	SaveGyroscope(ctx context.Context, g *domain.Gyroscope) error
	SaveGPS(ctx context.Context, g *domain.GPS) error
	SavePhoto(ctx context.Context, p *domain.Photo) error
}

type InlinePublisher struct {
	Target Processor
	Err    error
	Count  int
}

func (p *InlinePublisher) PublishGyroscope(ctx context.Context, g domain.Gyroscope) error {
	if p.Err != nil {
		return p.Err
	}
	p.Count++
	return p.Target.SaveGyroscope(ctx, &g)
}

func (p *InlinePublisher) PublishGPS(ctx context.Context, g domain.GPS) error {
	if p.Err != nil {
		return p.Err
	}
	p.Count++
	return p.Target.SaveGPS(ctx, &g)
}

func (p *InlinePublisher) PublishPhoto(ctx context.Context, ph domain.Photo) error {
	if p.Err != nil {
		return p.Err
	}
	p.Count++
	return p.Target.SavePhoto(ctx, &ph)
}
