package daily

import (
	"time"

	"mdoffice/internal/plugin"
)

type Note struct {
	File      string
	Exists    bool
	Elsewhere bool
}

func headless(h plugin.Host) *Plugin {
	return &Plugin{h: h, fresh: map[string]freshNote{}, offered: map[string]bool{}}
}

func NoteFor(h plugin.Host, day time.Time) Note {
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
