package daily

import (
	"path"
	"strings"
	"time"

	"mdoffice/internal/core/datefmt"
)

func (p *Plugin) nameFor(day time.Time) string { return p.nameWith(day, p.format()) }

func (p *Plugin) nameWith(day time.Time, format string) string {
	style, language := p.nameStyle(format)
	return style.Render(day, language)
}

func (p *Plugin) nameStyle(format string) (datefmt.Style, string) {
	language := p.locale().Language
	if !datefmt.IsMoment(format) || datefmt.FormatIn(sampleDay, format, language) == datefmt.FormatIn(sampleDay, format, "en") {
		return datefmt.Style{Format: format}, language
	}
	prefix := path.Join(p.h.VaultRoot(), p.folder()) + "/"
	files := p.h.Files()
	for i := len(files) - 1; i >= 0; i-- {
		rest, ok := strings.CutPrefix(files[i], prefix)
		if !ok || !strings.HasSuffix(rest, ".md") {
			continue
		}
		name := strings.TrimSuffix(rest, ".md")
		if day, ok := datefmt.ParseIn(name, format, language, time.Local); ok {
			if style, lang, ok := datefmt.NameStyle(day, name, format, language); ok {
				return style, lang
			}
		}
	}
	return datefmt.Style{Format: format}, language
}

func (p *Plugin) inFormat(file string) bool {
	_, ok := datefmt.ParseIn(strings.TrimSuffix(path.Base(file), ".md"), p.format(), p.locale().Language, time.Local)
	return ok
}

func (p *Plugin) todayElsewhere(day time.Time) (string, bool) {
	folders := []string{p.folder()}
	if g, _ := p.guess(); g.Count > 0 && g.Folder != p.folder() {
		folders = append(folders, g.Folder)
	}
	if p.notesRoot() != p.h.VaultRoot() {
		return "", false
	}
	for _, folder := range folders {
		prefix := path.Join(p.h.VaultRoot(), folder) + "/"
		for _, file := range p.h.Files() {
			rest, ok := strings.CutPrefix(file, prefix)
			if !ok || strings.Contains(rest, "/") || !strings.HasSuffix(rest, ".md") {
				continue
			}
			if found, ok := p.dayIn(prefix, file); ok && found.Equal(day) {
				return file, true
			}
		}
	}
	return "", false
}

func (p *Plugin) hasNotesInFormat() bool {
	_, files := p.notes()
	for _, file := range files {
		if p.inFormat(file) {
			return true
		}
	}
	return false
}
