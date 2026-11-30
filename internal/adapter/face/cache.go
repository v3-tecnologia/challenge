package face

import (
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"telemetry/internal/domain"
	"telemetry/internal/usecase"
)

var lookups = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "telemetry_face_cache_lookups_total", Help: "Face comparison cache lookups by result (hit, miss).",
}, []string{"result"})

type Cache struct {
	inner usecase.FaceComparator
	ttl   time.Duration
	max   int
	now   func() time.Time

	mu    sync.Mutex
	order *list.List
	items map[string]*list.Element
}

type entry struct {
	key     string
	value   domain.FaceComparison
	expires time.Time
}

type CacheOption func(*Cache)

func WithClock(now func() time.Time) CacheOption { return func(c *Cache) { c.now = now } }

func NewCache(inner usecase.FaceComparator, ttl time.Duration, maxEntries int, opts ...CacheOption) *Cache {
	c := &Cache{
		inner: inner, ttl: ttl, max: maxEntries,
		now:   time.Now,
		order: list.New(), items: map[string]*list.Element{},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

func (c *Cache) Compare(ctx context.Context, source, target domain.FaceImage) (domain.FaceComparison, error) {
	key := source.Key + "|" + target.Key
	if v, ok := c.get(key); ok {
		lookups.WithLabelValues("hit").Inc()
		v.Cached = true
		return v, nil
	}
	lookups.WithLabelValues("miss").Inc()
	result, err := c.inner.Compare(ctx, source, target)
	if err != nil {
		return domain.FaceComparison{}, err
	}
	c.put(key, result)
	return result, nil
}

func (c *Cache) get(key string) (domain.FaceComparison, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return domain.FaceComparison{}, false
	}
	e := el.Value.(*entry)
	if !c.now().Before(e.expires) {
		c.order.Remove(el)
		delete(c.items, key)
		return domain.FaceComparison{}, false
	}
	c.order.MoveToFront(el)
	return e.value, true
}

func (c *Cache) put(key string, v domain.FaceComparison) {
	c.mu.Lock()
	defer c.mu.Unlock()
	exp := c.now().Add(c.ttl)
	if el, ok := c.items[key]; ok {
		e := el.Value.(*entry)
		e.value, e.expires = v, exp
		c.order.MoveToFront(el)
		return
	}
	c.items[key] = c.order.PushFront(&entry{key: key, value: v, expires: exp})
	for c.order.Len() > c.max {
		oldest := c.order.Back()
		c.order.Remove(oldest)
		delete(c.items, oldest.Value.(*entry).key)
	}
}
