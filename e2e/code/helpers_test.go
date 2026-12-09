package code_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const (
	binary    = "./cmd/mdo"
	fakeLSP   = "./internal/adapters/lsp/testdata/fakelsp"
	noServers = "[plugins.code]\nlanguage_servers = false\n"
)

func writeTree(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		harness.WriteFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
}

var goProject = map[string]string{
	"go.mod":     "module example.com/shop\n\ngo 1.22\n",
	".gitignore": "gen/\n*.log\n",
	"store/store.go": `package store

type Store struct {
	items map[string]int
}

func New() *Store { return &Store{items: map[string]int{}} }

func (s *Store) Add(name string, n int) {
	s.items[name] += n
}

func Open(path string) (*Store, error) {
	return New(), nil
}
`,
	"web/open.go": `package web

func Open() string { return "web" }
`,
	"cmd/shop/main.go": `package main

import (
	"fmt"

	"example.com/shop/store"
)

func main() {
	s, _ := store.Open("db")
	s.Add("apple", 3)
	fmt.Println(total(s))
}

func total(s *store.Store) int {
	return len("items")
}
`,
	"gen/items_gen.go":        "package gen\n\nvar items = 1\n",
	"node_modules/x/items.js": "var items = 1\n",
	"debug.log":               "items items items\n",
	"assets/logo.bin":         "items\x00\x01\x02",
}

var pyProject = map[string]string{
	"pyproject.toml": "[project]\nname = \"zoo\"\n",
	"zoo/animals.py": `class Animal:
    def __init__(self, name):
        self.name = name

    def speak(self):
        return "..."


def make_animal(name):
    return Animal(name)
`,
	"zoo/main.py": `from zoo.animals import make_animal


def run():
    pet = make_animal("rex")
    return pet.speak()
`,
	".venv/lib/site.py": "def make_animal():\n    pass\n",
}

var jsProject = map[string]string{
	"package.json": "{\"name\": \"ui\"}\n",
	"src/draw/canvas.js": `export function render(scene) {
  return scene.length;
}
`,
	"src/text/label.js": `export function render(text) {
  return text.trim();
}
`,
	"src/main.js": `import { render } from "./draw/canvas.js";

const scene = [];
console.log(render(scene));

export const sum = (a, b) => a + b;
console.log(sum(1, 2));
`,
}

func project(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, files)
	return dir
}

func open(t testing.TB, dir, file string, l harness.Launch) *rig.Term {
	t.Helper()
	l.Cmd = binary
	l.Dir = dir
	l.Args = append([]string{"."}, file)
	if l.Config == "" {
		l.Config = noServers
	}
	tm := harness.Start(t, l)
	tm.WaitFor(filepath.Base(file))
	return tm
}

func goTo(tm *rig.Term, line, col int) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(itoa(line) + ":" + itoa(col))
	tm.Press("enter")
	tm.WaitGone("Go to Line")
}

func itoa(n int) string { return strconv.Itoa(n) }

func statusLine(s *rig.Screen) string {
	lines := strings.Split(s.Text(), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return lines[i]
		}
	}
	return ""
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
