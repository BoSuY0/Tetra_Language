package tobj

import "sync"

// ObjectCache keeps a bounded collection of fixed runtime objects. Each
// constructor must depend only on its key. Callers own their returned copies.
type ObjectCache[K comparable] struct {
	mu      sync.Mutex
	limit   int
	entries map[K]func() (*Object, error)
}

func NewObjectCache[K comparable](limit int) *ObjectCache[K] {
	return &ObjectCache[K]{limit: limit, entries: make(map[K]func() (*Object, error))}
}

func (c *ObjectCache[K]) Build(key K, build func() (*Object, error)) (*Object, error) {
	if c.limit < 1 {
		return build()
	}
	c.mu.Lock()
	load := c.entries[key]
	if load == nil {
		if len(c.entries) >= c.limit {
			for old := range c.entries {
				delete(c.entries, old)
				break
			}
		}
		load = CacheObject(build)
		c.entries[key] = load
	}
	c.mu.Unlock()
	return load()
}
