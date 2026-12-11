package clipboard

import (
	"os"
	"sync"

	sys "github.com/atotto/clipboard"

	"mdoffice/internal/ports"
)

const EnvMode = "MDO_CLIPBOARD"

type Backend interface {
	ReadAll() (string, error)
	WriteAll(text string) error
}

type systemBackend struct{}

func (systemBackend) ReadAll() (string, error)   { return sys.ReadAll() }
func (systemBackend) WriteAll(text string) error { return sys.WriteAll(text) }

type Clipboard struct {
	mu      sync.Mutex
	backend Backend
	mem     string

	stale     bool
	usedLocal bool
}

var _ ports.Clipboard = (*Clipboard)(nil)

func New() *Clipboard {
	if os.Getenv(EnvMode) == "memory" || sys.Unsupported || remoteWithoutDisplay(os.Getenv) {
		return NewMemory()
	}
	return NewWithBackend(systemBackend{})
}

func remoteWithoutDisplay(getenv func(string) string) bool {
	remote := getenv("SSH_TTY") != "" || getenv("SSH_CONNECTION") != ""
	return remote && getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == ""
}

func NewMemory() *Clipboard { return &Clipboard{} }

func NewWithBackend(b Backend) *Clipboard { return &Clipboard{backend: b} }

func (c *Clipboard) Write(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mem = text
	c.stale, c.usedLocal = true, true
	if c.backend != nil && c.backend.WriteAll(text) == nil {
		c.stale, c.usedLocal = false, false
	}
	return nil
}

func (c *Clipboard) Read() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.backend != nil && !c.stale {

		if text, err := c.backend.ReadAll(); err == nil && text != "" {
			c.mem, c.usedLocal = text, false
			return text, nil
		}
	}
	c.usedLocal = true
	return c.mem, nil
}

func (c *Clipboard) UsedFallback() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.usedLocal
}
