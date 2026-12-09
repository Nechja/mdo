package llm

import (
	"sync"

	"mdoffice/internal/ports"
)

const maxCachedUnits = 4096

type unitCache struct {
	mu      sync.Mutex
	results map[string][]ports.GrammarIssue
}

func unitKey(text string, mask []bool) string {
	bits := make([]byte, len(mask))
	for i, m := range mask {
		if m {
			bits[i] = 1
		}
	}
	return text + "\x00" + string(bits)
}

func (c *unitCache) get(key string) ([]ports.GrammarIssue, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	found, ok := c.results[key]
	return found, ok
}

func (c *unitCache) put(key string, found []ports.GrammarIssue) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.results == nil || len(c.results) >= maxCachedUnits {
		c.results = map[string][]ports.GrammarIssue{}
	}
	c.results[key] = found
}
