package export

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

const (
	exportsFolder  = "exports"
	maxEmbedDepth  = 8
	compileTitle   = "Compile Folder"
	compileCommand = "export.compile"
)

type source struct {
	name     string
	path     string
	dir      string
	lines    []string
	title    string
	folder   string
	expanded bool
}

func (p *Plugin) documentSource(doc plugin.Document) source {
	buf := doc.Buffer()
	lines := make([]string, buf.LineCount())
	for i := range lines {
		lines[i] = buf.Line(i)
	}
	src := source{name: strings.TrimSuffix(doc.Name(), filepath.Ext(doc.Name())), path: doc.Path(), lines: lines}
	src.dir = filepath.ToSlash(p.h.VaultRoot())
	if src.path != "" {
		src.dir = path.Dir(filepath.ToSlash(src.path))
	}
	return src
}

func embedTarget(line string) (string, bool) {
	if indentOf(line) > 3 {
		return "", false
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(line), "![[")
	if !ok {
		return "", false
	}
	body, ok = strings.CutSuffix(body, "]]")
	if !ok || strings.Contains(body, "]]") || strings.Contains(body, "[[") {
		return "", false
	}
	target, _, _ := strings.Cut(body, "|")
	target = strings.TrimSpace(target)
	if target == "" || strings.Contains(target, "#") || isPictureFile(target) {
		return "", false
	}
	return target, true
}

var inlineDestination = regexp.MustCompile(`\]\((<[^>\n]*>|[^)\s]+)`)

func (p *Plugin) expandEmbeds(from, base string, lines []string) []string {
	chain := map[string]bool{}
	if from != "" {
		chain[filepath.ToSlash(filepath.Clean(from))] = true
	}
	return p.expand(from, base, lines, chain, 0)
}

func (p *Plugin) expand(from, base string, lines []string, chain map[string]bool, depth int) []string {
	prefix := "."
	if from != "" {
		if rel, err := filepath.Rel(base, path.Dir(filepath.ToSlash(from))); err == nil {
			prefix = filepath.ToSlash(rel)
		}
	}
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if f, ok := openFence(line); ok {
			end, _ := fenceEnd(lines, i, f)
			end = min(end, len(lines)-1)
			out = append(out, lines[i:end+1]...)
			i = end
			continue
		}
		note, ok := p.embeddedNote(from, line, chain, depth)
		var body []string
		if ok {
			var err error
			body, err = p.noteBody(note)
			ok = err == nil
		}
		if !ok {
			out = append(out, rebaseDestinations(line, prefix))
			continue
		}
		chain[note] = true
		out = append(out, "")
		out = append(out, p.expand(note, base, body, chain, depth+1)...)
		out = append(out, "")
		delete(chain, note)
	}
	return out
}

func rebaseDestinations(line, prefix string) string {
	if prefix == "." || !strings.Contains(line, "](") {
		return line
	}
	return inlineDestination.ReplaceAllStringFunc(line, func(match string) string {
		dest := match[2:]
		angled := strings.HasPrefix(dest, "<")
		inner := strings.TrimSuffix(strings.TrimPrefix(dest, "<"), ">")
		if inner == "" || urlScheme(inner) != "" || strings.HasPrefix(inner, "#") || strings.HasPrefix(inner, "/") {
			return match
		}
		joined := path.Join(prefix, inner)
		if angled || strings.Contains(joined, " ") {
			return "](<" + joined + ">"
		}
		return "](" + joined
	})
}

func (p *Plugin) embeddedNote(from, line string, chain map[string]bool, depth int) (string, bool) {
	target, ok := embedTarget(line)
	v := p.h.Vault()
	if !ok || depth >= maxEmbedDepth || v == nil {
		return "", false
	}
	resolved, ok := v.Resolve(from, target)
	if !ok || resolved == "" || !vault.IsNote(resolved) {
		return "", false
	}
	if !path.IsAbs(filepath.ToSlash(resolved)) {
		resolved = filepath.Join(p.h.VaultRoot(), resolved)
	}
	resolved = filepath.ToSlash(filepath.Clean(resolved))
	return resolved, !chain[resolved]
}

func (p *Plugin) noteBody(file string) ([]string, error) {
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\ufeff")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if fm, ok := mdlink.ParseFrontMatter(text); ok && fm.Present {
		lines = lines[min(len(lines), fm.EndLine+1):]
	}
	return lines, nil
}

func (p *Plugin) compileFolder() {
	initial := "."
	if doc := p.h.ActiveDocument(); doc != nil && doc.Path() != "" {
		if rel, ok := p.vaultRelative(path.Dir(filepath.ToSlash(doc.Path()))); ok {
			initial = rel
		}
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:    compileTitle,
		Label:    "Folder to compile (vault-relative)",
		Initial:  initial,
		Validate: p.folderProblem,
		OnAccept: func(value string) {
			folder := p.absolute(value)
			p.choose("Compile "+p.folderName(folder), func(f format) { p.startFrom(p.folderSource(folder), f) })
		},
		OnCancel: func() { p.h.SetStatusMessage("Compile cancelled") },
	})
}

func (p *Plugin) folderProblem(value string) string {
	folder := p.absolute(value)
	if info, err := p.h.FS().Stat(folder); err != nil || !info.IsDir() {
		return "No such folder"
	}
	if len(p.folderNotes(folder)) == 0 {
		return "That folder has no notes"
	}
	return ""
}

func (p *Plugin) folderName(folder string) string {
	return path.Base(filepath.ToSlash(folder))
}

func (p *Plugin) folderNotes(folder string) []string {
	entries, err := p.h.ListDir(folder)
	if err != nil {
		return nil
	}
	var notes []string
	for _, e := range entries {
		file := filepath.ToSlash(filepath.Clean(e.Path))
		switch {
		case e.IsDir && file != p.exportsDir():
			notes = append(notes, p.folderNotes(file)...)
		case !e.IsDir && vault.IsNote(file):
			notes = append(notes, file)
		}
	}
	return notes
}

func (p *Plugin) folderSource(folder string) source {
	name := p.folderName(folder)
	src := source{name: name, title: name, dir: filepath.ToSlash(folder), folder: folder, expanded: true}
	for _, note := range p.folderNotes(folder) {
		body, err := p.noteBody(note)
		if err != nil {
			continue
		}
		if src.path == "" {
			src.path = note
		} else {
			src.lines = append(src.lines, "", pageBreak, "")
		}
		src.lines = append(src.lines, p.expandEmbeds(note, src.dir, body)...)
	}
	return src
}
