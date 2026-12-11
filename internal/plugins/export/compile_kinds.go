package export

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/embed"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/refnote"
)

const (
	kindReferences = "references"
	kindDaily      = "daily note"
	kindTable      = "table"
	kindDraft      = "draft"
	minTableRows   = 2
)

var draftStatuses = []string{"draft", "entwurf", "borrador", "brouillon", "bozza", "rascunho", "concept"}

func (p *Plugin) noteKind(file string) string {
	text, err := p.noteText(file)
	if err != nil {
		return ""
	}
	body := embed.Body(text)
	switch {
	case refnote.IsNote(file, body):
		return kindReferences
	case drafted(text):
		return kindDraft
	case p.inDailyFolder(file):
		return kindDaily
	case tableOnly(body):
		return kindTable
	}
	return ""
}

func drafted(text string) bool {
	fm, ok := mdlink.ParseFrontMatter(text)
	if !ok || !fm.Present {
		return false
	}
	for _, v := range fm.Fields["draft"] {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "yes", "ja", "sí", "si", "oui":
			return true
		}
	}
	for _, v := range fm.Fields["status"] {
		if slices.Contains(draftStatuses, strings.ToLower(strings.TrimSpace(v))) {
			return true
		}
	}
	return false
}

func (p *Plugin) dailyFolder() string {
	value, _ := p.h.OptionsOf("daily").Value("folder")
	folder, _ := value.(string)
	folder = strings.Trim(filepath.ToSlash(strings.TrimSpace(folder)), "/")
	if folder == "" || folder == "." {
		return ""
	}
	if !path.IsAbs(folder) {
		folder = path.Join(filepath.ToSlash(p.h.VaultRoot()), folder)
	}
	return path.Clean(folder)
}

func (p *Plugin) inDailyFolder(file string) bool {
	daily := p.dailyFolder()
	return daily != "" && strings.HasPrefix(file, daily+"/")
}

func tableOnly(lines []string) bool {
	rows := 0
	for _, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
		case strings.HasPrefix(t, "|"):
			rows++
		default:
			return false
		}
	}
	return rows >= minTableRows
}
