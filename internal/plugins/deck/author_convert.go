package deck

import (
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const cmdFromDocument = ID + ".new-presentation-from-document"

func fenceMarker(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

func withoutFrontMatter(lines []string) []string {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return lines
	}
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
			return lines[i+1:]
		}
	}
	return lines
}

func trimBlankEnd(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func slidesFromNote(lines []string, name string) (string, int) {
	lines = withoutFrontMatter(lines)
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	var out []string
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "# ") {
		out = append(out, "# "+name, "")
	}
	slides := 1
	fenced := false
	for i, line := range lines {
		if fenceMarker(line) {
			fenced = !fenced
		}
		switch {
		case fenced:
		case dashes(line) && (i == 0 || strings.TrimSpace(lines[i-1]) == ""):
			continue
		case strings.HasPrefix(line, "## ") && len(trimBlankEnd(out)) > 0:
			out = append(trimBlankEnd(out), "", "---", "")
			slides++
		}
		if said, ok := sayLine(line); ok && !fenced {
			line = "<!-- notes: " + said + " -->"
		}
		out = append(out, line)
	}
	return strings.Join(trimBlankEnd(out), "\n") + "\n", slides
}

func sayLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < len("say:") || !strings.EqualFold(trimmed[:len("say:")], "say:") {
		return "", false
	}
	said := strings.TrimSpace(trimmed[len("say:"):])
	return strings.ReplaceAll(said, "-->", "->"), said != ""
}

func (p *Plugin) newFromDocument(d plugin.Document) {
	stem := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	initial := stem + " slides.md"
	if !d.Untitled() && d.Path() != "" {
		initial = p.h.RelPath(filepath.Join(filepath.Dir(d.Path()), initial))
	}
	lines := snapshot(d.Buffer())
	p.h.Prompt(plugin.PromptOptions{
		Title: "New Presentation from " + d.Name(), Label: "File name for the slides; each ## heading starts a slide, Say: lines become speaker notes", Initial: initial,
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Type a file name"
			}
			if p.h.VaultFiles().Exists(p.vaultPath(value)) {
				return "That file already exists"
			}
			return ""
		},
		OnAccept: func(value string) {
			content, count := slidesFromNote(lines, stem)
			deck := p.h.NewDocument(content)
			p.decks[deck.ID()] = true
			if err := p.h.SaveDocumentAs(deck, p.vaultPath(value)); err != nil {
				p.report("New Presentation", err)
				return
			}
			p.h.RevealPosition(deck, buffer.Pos{})
			p.h.FocusEditor()
			p.h.Toast(plugin.ToastSuccess, "Made "+plural(count, "slide")+" from "+d.Name()+" · F5 presents")
		},
	})
}

func (p *Plugin) vaultPath(value string) string {
	value = strings.TrimSpace(value)
	if path.Ext(value) == "" {
		value += ".md"
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(p.h.VaultRoot(), value)
	}
	return filepath.Clean(value)
}
