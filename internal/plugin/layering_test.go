package plugin_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPluginsReachSideEffectsOnlyThroughTheHost(t *testing.T) {
	root := filepath.Join("..", "plugins")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, spec := range file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			switch {
			case imported == "os/exec":
				t.Errorf("%s runs programs directly; go through a port on the host", rel)
			case strings.HasPrefix(imported, "mdoffice/internal/adapters/"):
				t.Errorf("%s imports %s; plugins reach adapters only through the host", rel, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
