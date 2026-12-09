package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func isDirective(text string) bool {
	if !strings.HasPrefix(text, "//") {
		return false
	}
	rest := text[2:]
	for _, p := range []string{"go:", "line ", "export ", "nolint", "lint:"} {
		if strings.HasPrefix(rest, p) {
			return true
		}
	}
	return strings.HasPrefix(rest, " Output:") || strings.HasPrefix(rest, " Unordered output:") || strings.HasPrefix(rest, " Code generated")
}

func process(path, docsDir, root string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return err
	}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"C"` {
			return nil
		}
	}
	inExample := strings.HasSuffix(path, "_test.go")
	var kept []*ast.CommentGroup
	for _, g := range f.Comments {
		var list []*ast.Comment
		output := false
		for _, c := range g.List {
			if isDirective(c.Text) {
				if strings.Contains(c.Text, "utput:") {
					if !inExample {
						continue
					}
					output = true
				}
				list = append(list, c)
			} else if output {
				list = append(list, c)
			}
		}
		if len(list) > 0 {
			kept = append(kept, &ast.CommentGroup{List: list})
		}
	}
	f.Comments = kept
	clear := func(g **ast.CommentGroup) {
		if *g == nil {
			return
		}
		var list []*ast.Comment
		for _, c := range (*g).List {
			if isDirective(c.Text) && !strings.Contains(c.Text, "utput:") {
				list = append(list, c)
			}
		}
		if len(list) == 0 {
			*g = nil
			return
		}
		ng := &ast.CommentGroup{List: list}
		*g = ng
	}
	clear(&f.Doc)
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.GenDecl:
			clear(&x.Doc)
		case *ast.FuncDecl:
			clear(&x.Doc)
		case *ast.Field:
			clear(&x.Doc)
			clear(&x.Comment)
		case *ast.ValueSpec:
			clear(&x.Doc)
			clear(&x.Comment)
		case *ast.TypeSpec:
			clear(&x.Doc)
			clear(&x.Comment)
		case *ast.ImportSpec:
			clear(&x.Doc)
			clear(&x.Comment)
		}
		return true
	})
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return err
	}
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return err
	}
	if len(f.Decls) == 0 && filepath.Base(path) == "doc.go" {
		entries, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.go"))
		if len(entries) > 1 {
			return os.Remove(path)
		}
	}
	if bytes.Equal(out, src) {
		return nil
	}
	return os.WriteFile(path, out, 0o644)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: stripcomments [-docs dir] path...")
		os.Exit(2)
	}
	args := os.Args[1:]
	docs := ""
	if args[0] == "-docs" {
		docs, args = args[1], args[2:]
	}
	root, _ := os.Getwd()
	failed := false
	for _, a := range args {
		filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
				return nil
			}
			abs, _ := filepath.Abs(p)
			if err := process(abs, docs, root); err != nil {
				fmt.Fprintln(os.Stderr, p+":", err)
				failed = true
			}
			return nil
		})
	}
	if failed {
		os.Exit(1)
	}
}
