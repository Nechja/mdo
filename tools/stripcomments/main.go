package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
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
	for _, p := range []string{"go:", "line ", "export ", "lint:"} {
		if strings.HasPrefix(rest, p) {
			return true
		}
	}
	return strings.HasPrefix(rest, " Output:") || strings.HasPrefix(rest, " Unordered output:") || strings.HasPrefix(rest, " Code generated")
}

func importsC(f *ast.File) bool {
	for _, imp := range f.Imports {
		if imp.Path.Value == `"C"` {
			return true
		}
	}
	return false
}

func checkFile(path string, out io.Writer) (int, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return 0, err
	}
	if importsC(f) {
		return 0, nil
	}
	inExample := strings.HasSuffix(path, "_test.go")
	bad := 0
	for _, g := range f.Comments {
		output := false
		for _, c := range g.List {
			if isDirective(c.Text) {
				if strings.Contains(c.Text, "utput:") {
					if !inExample {
						pos := fset.Position(c.Pos())
						fmt.Fprintf(out, "%s:%d: non-directive comment\n", path, pos.Line)
						bad++
						continue
					}
					output = true
				}
				continue
			}
			if output {
				continue
			}
			pos := fset.Position(c.Pos())
			fmt.Fprintf(out, "%s:%d: non-directive comment\n", path, pos.Line)
			bad++
		}
	}
	return bad, nil
}

func process(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return err
	}
	if importsC(f) {
		return nil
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

func run(args []string, stderr io.Writer) int {
	check := false
	var paths []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-check", "--check":
			check = true
		case "-docs":
			i++
		default:
			paths = append(paths, args[i])
		}
	}
	if len(paths) == 0 {
		fmt.Fprintln(stderr, "usage: stripcomments [-check] [-docs dir] path...")
		return 2
	}
	failed := false
	for _, a := range paths {
		_ = filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
				return nil
			}
			if check {
				n, cerr := checkFile(p, stderr)
				if cerr != nil {
					fmt.Fprintln(stderr, p+":", cerr)
					failed = true
				} else if n > 0 {
					failed = true
				}
				return nil
			}
			abs, _ := filepath.Abs(p)
			if err := process(abs); err != nil {
				fmt.Fprintln(stderr, p+":", err)
				failed = true
			}
			return nil
		})
	}
	if failed {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}
