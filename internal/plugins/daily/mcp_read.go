package daily

import (
	"time"

	"mdoffice/internal/core/history"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type TodayHost interface {
	FS() ports.FS
	VaultRoot() string
	CodeProject() bool
	Settings() settings.Settings
	Getenv(key string) string
	Files() []string
	RelPath(path string) string
	StateDir() string
	CheckDerivedWrite(path string) error
	Documents() []plugin.Document
	Toast(level plugin.ToastLevel, text string)
	Logf(format string, args ...any)
	RewriteNote(path string, change func(old []byte) []byte) error
	KeepVersion(path string, data []byte, reason history.Reason) error
	Options() plugin.Options
}

type headlessHost struct {
	plugin.Host
	t TodayHost
}

func (h headlessHost) FS() ports.FS                               { return h.t.FS() }
func (h headlessHost) VaultRoot() string                          { return h.t.VaultRoot() }
func (h headlessHost) CodeProject() bool                          { return h.t.CodeProject() }
func (h headlessHost) Settings() settings.Settings                { return h.t.Settings() }
func (h headlessHost) Getenv(key string) string                   { return h.t.Getenv(key) }
func (h headlessHost) Files() []string                            { return h.t.Files() }
func (h headlessHost) RelPath(path string) string                 { return h.t.RelPath(path) }
func (h headlessHost) StateDir() string                           { return h.t.StateDir() }
func (h headlessHost) CheckDerivedWrite(path string) error        { return h.t.CheckDerivedWrite(path) }
func (h headlessHost) Documents() []plugin.Document               { return h.t.Documents() }
func (h headlessHost) Toast(level plugin.ToastLevel, text string) { h.t.Toast(level, text) }
func (h headlessHost) Logf(format string, args ...any)            { h.t.Logf(format, args...) }
func (h headlessHost) RewriteNote(path string, change func(old []byte) []byte) error {
	return h.t.RewriteNote(path, change)
}
func (h headlessHost) KeepVersion(path string, data []byte, reason history.Reason) error {
	return h.t.KeepVersion(path, data, reason)
}
func (h headlessHost) Options() plugin.Options { return h.t.Options() }

type Note struct {
	File      string
	Exists    bool
	Elsewhere bool
}

func headless(h TodayHost) *Plugin {
	if full, ok := h.(plugin.Host); ok {
		return &Plugin{h: full, fresh: map[string]freshNote{}, offered: map[string]bool{}}
	}
	return &Plugin{h: headlessHost{t: h}, fresh: map[string]freshNote{}, offered: map[string]bool{}}
}

func NoteFor(h TodayHost, day time.Time) Note {
	return headless(h).noteFor(time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local))
}

func (p *Plugin) noteFor(day time.Time) Note {
	root := p.notesRoot()
	if root != p.h.VaultRoot() {
		n := Note{Elsewhere: true}
		if root != "" {
			n.File = p.fileFor(day)
			_, err := p.h.FS().Stat(n.File)
			n.Exists = err == nil
		}
		return n
	}
	file := p.fileFor(day)
	if _, err := p.h.FS().Stat(file); err == nil {
		return Note{File: file, Exists: true}
	}
	if other, ok := p.todayElsewhere(day); ok {
		return Note{File: other, Exists: true}
	}
	return Note{File: file}
}
