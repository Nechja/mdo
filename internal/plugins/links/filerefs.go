package links

import (
	"path"
	"regexp"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

var lineSuffix = regexp.MustCompile(`^(.*?)(?::(\d+))?(?::(\d+))?$`)

type fileRef struct {
	file string
	pos  buffer.Pos
}

func splitLineSuffix(target string) (string, buffer.Pos) {
	m := lineSuffix.FindStringSubmatch(target)
	if m == nil || m[1] == "" {
		return target, buffer.Pos{}
	}
	var pos buffer.Pos
	if line, err := strconv.Atoi(m[2]); err == nil && line > 0 {
		pos.Line = line - 1
	}
	if col, err := strconv.Atoi(m[3]); err == nil && col > 0 {
		pos.Col = col - 1
	}
	return m[1], pos
}

func (p *Plugin) existingFile(d plugin.Document, target string) (fileRef, bool) {
	name, pos := splitLineSuffix(strings.TrimSpace(target))
	if name == "" || strings.Contains(name, "://") {
		return fileRef{}, false
	}
	candidates := []string{path.Join(p.h.VaultRoot(), name)}
	if !strings.HasPrefix(name, "/") {
		candidates = append([]string{path.Join(path.Dir(p.sourcePath(d)), name)}, candidates...)
	} else {
		candidates = append(candidates, path.Clean(name))
	}
	for _, file := range candidates {
		if info, err := p.h.FS().Stat(file); err == nil && !info.IsDir() {
			return fileRef{file: file, pos: pos}, true
		}
	}
	return fileRef{}, false
}

func (p *Plugin) openFileRef(ref fileRef) {
	open := func() {
		if _, err := p.navigate(ref.file, ref.pos); err != nil {
			p.h.Toast(plugin.ToastError, "Could not open "+p.h.RelPath(ref.file)+": "+plugin.ErrorReason(err))
		}
	}
	if p.h.CheckDerivedWrite(ref.file) == nil {
		open()
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Open file outside the notes folder?",
		Message: ref.file,
		Buttons: []plugin.Button{{Label: "Open"}, {Label: "Cancel", Default: true}},
		OnChoice: func(choice int) {
			if choice == 0 {
				open()
			}
		},
	})
}

func (p *Plugin) followFileLink(d plugin.Document, target string) bool {
	ref, ok := p.existingFile(d, target)
	if ok {
		p.openFileRef(ref)
	}
	return ok
}

const pathStops = " \t\"'`<>()[]{},;|*"

func pathTokenAt(line string, col int) string {
	if col > len(line) {
		return ""
	}
	start := strings.LastIndexAny(line[:col], pathStops) + 1
	end := len(line)
	if i := strings.IndexAny(line[col:], pathStops); i >= 0 {
		end = col + i
	}
	return strings.TrimRight(line[start:end], ".:")
}

func (p *Plugin) followPathAt(d plugin.Document, pos buffer.Pos) bool {
	token := pathTokenAt(d.Buffer().Line(pos.Line), pos.Col)
	if !strings.Contains(token, "/") && !strings.Contains(token, ".") {
		return false
	}
	return p.followFileLink(d, token)
}
