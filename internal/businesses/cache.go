package businesses

import (
	"encoding/json"
	"os"
	"sync"
)

// cachedJSON caches a parsed JSON file keyed by path and modification time.
type cachedJSON[T any] struct {
	mu    sync.RWMutex
	path  string
	mtime int64
	value *T
}

func (c *cachedJSON[T]) load(path string, transform func([]byte) (*T, error)) (*T, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	mtime := info.ModTime().UnixNano()

	c.mu.RLock()
	if c.value != nil && c.path == path && c.mtime == mtime {
		v := c.value
		c.mu.RUnlock()
		return v, nil
	}
	c.mu.RUnlock()

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, err := transform(b)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.path = path
	c.mtime = mtime
	c.value = v
	c.mu.Unlock()
	return v, nil
}

func unmarshalJSON[T any](b []byte) (*T, error) {
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return &v, nil
}
