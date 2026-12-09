package imagecell

import (
	"container/list"
	"fmt"
	"io/fs"
	"sync"
	"time"
)

type Source interface {
	Stat(path string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
}

type Cache struct {
	mu      sync.Mutex
	limit   int
	order   *list.List
	entries map[string]*list.Element
	decodes int
}

type cacheEntry struct {
	path    string
	modTime time.Time
	size    int64
	image   *Image
	err     error
}

func NewCache(limit int) *Cache {
	return &Cache{limit: max(1, limit), order: list.New(), entries: map[string]*list.Element{}}
}

var shared = NewCache(48)

const DecodeSlots = 2

var decodeSlots = make(chan struct{}, DecodeSlots)

func Load(src Source, path string) (*Image, error) { return shared.Load(src, path) }

func Peek(path string) (*Image, bool) { return shared.Peek(path) }

func (c *Cache) Peek(path string) (*Image, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[path]
	if !ok {
		return nil, false
	}
	e := el.Value.(*cacheEntry)
	if e.image == nil {
		return nil, false
	}
	c.order.MoveToFront(el)
	return e.image, true
}

func (c *Cache) Load(src Source, path string) (*Image, error) {
	info, err := src.Stat(path)
	if err != nil {
		c.forget(path)
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder", path)
	}
	if im, err, ok := c.lookup(path, info); ok {
		return im, err
	}
	var im *Image
	if info.Size() > MaxFileBytes {
		err = ErrTooLarge
	} else {
		decodeSlots <- struct{}{}
		defer func() { <-decodeSlots }()
		if im, err, ok := c.lookup(path, info); ok {
			return im, err
		}
		var data []byte
		if data, err = src.ReadFile(path); err == nil {
			im, err = decodeBytes(data)
		}
	}
	c.store(&cacheEntry{path: path, modTime: info.ModTime(), size: info.Size(), image: im, err: err})
	return im, err
}

func (c *Cache) lookup(path string, info fs.FileInfo) (*Image, error, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[path]
	if !ok {
		return nil, nil, false
	}
	e := el.Value.(*cacheEntry)
	if !e.modTime.Equal(info.ModTime()) || e.size != info.Size() {
		return nil, nil, false
	}
	c.order.MoveToFront(el)
	return e.image, e.err, true
}

func (c *Cache) store(e *cacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.decodes++
	if el, ok := c.entries[e.path]; ok {
		el.Value = e
		c.order.MoveToFront(el)
		return
	}
	c.entries[e.path] = c.order.PushFront(e)
	for c.order.Len() > c.limit {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.entries, last.Value.(*cacheEntry).path)
	}
}

func (c *Cache) forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[path]; ok {
		c.order.Remove(el)
		delete(c.entries, path)
	}
}

func (c *Cache) Decodes() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.decodes
}

func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
