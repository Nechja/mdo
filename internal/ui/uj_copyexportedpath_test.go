package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
)

type terminalOnlyClipboard struct{}

func (terminalOnlyClipboard) Read() (string, error) { return "", nil }
func (terminalOnlyClipboard) Write(string) error    { return nil }
func (terminalOnlyClipboard) UsedFallback() bool    { return true }

func TestUJCopyPathOfAnExportShowsTheWholeRelativePathWithoutAClipboard(t *testing.T) {
	for _, rel := range []string{"exports/informe-trimestral.html", "Berichte/2027/Quartal.pdf", "a.docx"} {
		h := newHarnessWith(t, map[string]string{"a.md": "a\n"}, func(o *Options) { o.Clipboard = terminalOnlyClipboard{} })
		h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
		plugin.CopyExportedPath(h.m.hostFor("export"), filepath.Join(h.root, filepath.FromSlash(rel)))
		lines := strings.Split(strings.TrimRight(h.screen(), "\n"), "\n")
		if status := lines[len(lines)-1]; !strings.Contains(status, "Copied "+rel) {
			t.Fatalf("the status bar does not spell out %s:\n%s", rel, status)
		}
	}
}
