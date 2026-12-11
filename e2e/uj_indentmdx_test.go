package e2e

import (
	"path/filepath"
	"testing"
)

func TestUJIndentWidthComesFromTheFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, first, status, want string }{
		{"compose.yaml", "services:\n  web:\n    image: nginx\nend: 1\n", "services:", "Spaces: 2", "Ln 4, Col 3"},
		{"deploy.py", "def run():\n    if ready:\n        go()\nend = 1\n", "def run():", "Spaces: 4", "Ln 4, Col 5"},
		{"site.yml", "all:\n        hosts:\n                web1:\nend: 1\n", "all:", "Spaces: 8", "Ln 4, Col 9"},
	} {
		dir := vaultWith(t, map[string]string{tc.name: tc.text})
		tm := start(t, launch{dir: dir, args: []string{tc.name}, cols: 120, config: autosaveOff})
		tm.WaitFor(tc.first)
		tm.WaitFor(tc.status)
		tm.Press("ctrl+end")
		tm.Press("up")
		tm.Press("home")
		tm.Press("tab")
		tm.WaitFor(tc.want)
		expectFile(t, filepath.Join(dir, tc.name), tc.text)
		quit2(t, tm, dontSave)
	}
}

func TestUJMdxOpensAsMarkdown(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"docs/intro.mdx": "---\ntitle: Intro\n---\n\n# Getting started\n\n<Callout>Hi</Callout>\n"})
	tm := start(t, launch{dir: dir, args: []string{"docs/intro.mdx"}, cols: 120, config: autosaveOff})
	tm.WaitFor("Getting started")
	tm.ExpectNoText("Plain Text")
	quit(t, tm)
}
