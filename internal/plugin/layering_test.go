package plugin_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var pendingAdapterImports = map[string][]string{
	"grammar": {"mdoffice/internal/adapters/llm", "mdoffice/internal/adapters/llm/rules"},
}

func TestPluginsReachSideEffectsOnlyThroughTheHost(t *testing.T) {
	seen := map[string]bool{}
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
		top := strings.Split(filepath.ToSlash(rel), "/")[0]
		for _, spec := range file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			switch {
			case imported == "os/exec":
				t.Errorf("%s runs programs directly; go through a port on the host", rel)
			case strings.HasPrefix(imported, "mdoffice/internal/adapters/"):
				if !slices.Contains(pendingAdapterImports[top], imported) {
					t.Errorf("%s imports %s; plugins reach adapters only through the host", rel, imported)
				}
				seen[top+" "+imported] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for owner, imports := range pendingAdapterImports {
		for _, imported := range imports {
			if !seen[owner+" "+imported] {
				t.Errorf("%s no longer imports %s; drop it from the pending list", owner, imported)
			}
		}
	}
}
