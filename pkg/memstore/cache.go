package memstore

import (
	"sync"
	"time"
)

type cacheItem struct {
	value    string
	expireAt time.Time
}

type Cache struct {
	data      map[string]cacheItem
	mutex     sync.RWMutex
	stopCh    chan struct{}
	closeOnce sync.Once
}

func newCache() *Cache {
	c := &Cache{
		data:   make(map[string]cacheItem),
		stopCh: make(chan struct{}),
	}
	go c.cleanupLoop()
	return c
}

func (c *Cache) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.cleanupExpired()
		case <-c.stopCh:
			return
		}
	}
}

func (c *Cache) cleanupExpired() {
	now := time.Now()
	c.mutex.Lock()
	defer c.mutex.Unlock()

	for k, item := range c.data {
		if !item.expireAt.IsZero() && now.After(item.expireAt) {
			delete(c.data, k)
		}
	}
}

func (c *Cache) close() {
	c.closeOnce.Do(func() {
		close(c.stopCh)
	})
}

func (c *Cache) value(name string) (string, bool) {
	c.mutex.RLock()
	item, ok := c.data[name]
	c.mutex.RUnlock()
	if !ok {
		return "", false
	}

	if !item.expireAt.IsZero() && time.Now().After(item.expireAt) {
		c.mutex.Lock()
		if cur, exists := c.data[name]; exists && !cur.expireAt.IsZero() && time.Now().After(cur.expireAt) {
			delete(c.data, name)
		}
		c.mutex.Unlock()
		return "", false
	}

	return item.value, true
}

func (c *Cache) setValue(name string, value string, ttl time.Duration) {
	var expireAt time.Time
	if ttl > 0 {
		expireAt = time.Now().Add(ttl)
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.data[name] = cacheItem{
		value:    value,
		expireAt: expireAt,
	}
}

func (c *Cache) delete(name string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	delete(c.data, name)
}
