package deck

import (
	"path/filepath"
	"strings"

	"mdoffice/internal/core/embed"
)

const embedsLimit = 256

func (p *Plugin) noteExpander(dir string) *embed.Expander {
	base := dir
	if base == "" {
		base = p.h.VaultRoot()
	}
	return &embed.Expander{Base: filepath.ToSlash(base), Vault: p.h.Vault(), Root: p.h.VaultRoot(), Read: p.noteText, Flatten: true}
}

func (p *Plugin) noteText(file string) (string, error) {
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\ufeff"), nil
}

func (p *Plugin) withEmbeds(st *docState, body []string) []string {
	if !embed.Contains(body) {
		return body
	}
	key := st.path + "\x00" + strings.Join(body, "\n")
	if lines, ok := p.embeds[key]; ok {
		return lines
	}
	if len(p.embeds) >= embedsLimit {
		p.forgetEmbeds()
	}
	lines := p.noteExpander(st.dir).Expand(st.path, "", body, 0)
	p.embeds[key] = lines
	return lines
}

func (p *Plugin) forgetEmbeds() {
	if len(p.embeds) > 0 {
		p.embeds = map[string][]string{}
	}
}

func (p *Plugin) expandSlides(from, dir string) func([]string) []string {
	return func(body []string) []string {
		if !embed.Contains(body) {
			return body
		}
		return p.noteExpander(dir).Expand(from, "", body, 0)
	}
}
