package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultMaxDepth = 5

var forbiddenCoreExact = map[string]bool{
	"os":      true,
	"os/exec": true,
}

var forbiddenCorePrefixes = []string{
	"mdoffice/internal/ui",
	"mdoffice/internal/app",
	"mdoffice/internal/adapters",
	"mdoffice/internal/plugins",
}

func isCoreFile(path string) bool {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "internal/core/") && !strings.Contains(p, "/internal/core/") {
		return false
	}
	if strings.Contains(p, "/internal/core/theme/cmd/") || strings.HasPrefix(p, "internal/core/theme/cmd/") {
		return false
	}
	return true
}

func forbiddenCoreImport(imp string) bool {
	if forbiddenCoreExact[imp] {
		return true
	}
	for _, prefix := range forbiddenCorePrefixes {
		if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
			return true
		}
	}
	return false
}

func checkImports(path string, fset *token.FileSet, f *ast.File, out io.Writer) int {
	if !isCoreFile(path) {
		return 0
	}
	bad := 0
	for _, spec := range f.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if forbiddenCoreImport(imp) {
			pos := fset.Position(spec.Pos())
			fmt.Fprintf(out, "%s:%d: forbidden import %q in internal/core\n", path, pos.Line, imp)
			bad++
		}
	}
	return bad
}

func maxBlockDepth(body *ast.BlockStmt) int {
	if body == nil {
		return 0
	}
	return maxStmtsDepth(body.List, 0)
}

func maxStmtsDepth(stmts []ast.Stmt, cur int) int {
	best := cur
	for _, st := range stmts {
		if d := maxStmtDepth(st, cur); d > best {
			best = d
		}
	}
	return best
}

func maxStmtDepth(st ast.Stmt, cur int) int {
	if st == nil {
		return cur
	}
	switch s := st.(type) {
	case *ast.BlockStmt:
		return maxStmtsDepth(s.List, cur)
	case *ast.IfStmt:
		best := maxStmtsDepth(s.Body.List, cur+1)
		if s.Else != nil {
			if _, isElseIf := s.Else.(*ast.IfStmt); isElseIf {
				if d := maxStmtDepth(s.Else, cur); d > best {
					best = d
				}
			} else if d := maxStmtDepth(s.Else, cur+1); d > best {
				best = d
			}
		}
		return best
	case *ast.ForStmt:
		return maxStmtsDepth(s.Body.List, cur+1)
	case *ast.RangeStmt:
		return maxStmtsDepth(s.Body.List, cur+1)
	case *ast.SwitchStmt:
		return maxCaseListDepth(s.Body.List, cur+1)
	case *ast.TypeSwitchStmt:
		return maxCaseListDepth(s.Body.List, cur+1)
	case *ast.SelectStmt:
		return maxCaseListDepth(s.Body.List, cur+1)
	case *ast.LabeledStmt:
		return maxStmtDepth(s.Stmt, cur)
	default:
		return cur
	}
}

func maxCaseListDepth(stmts []ast.Stmt, cur int) int {
	best := cur
	for _, st := range stmts {
		switch c := st.(type) {
		case *ast.CaseClause:
			if d := maxStmtsDepth(c.Body, cur); d > best {
				best = d
			}
		case *ast.CommClause:
			if d := maxStmtsDepth(c.Body, cur); d > best {
				best = d
			}
		}
	}
	return best
}

func checkDepth(path string, fset *token.FileSet, f *ast.File, maxDepth int, out io.Writer) int {
	bad := 0
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		depth := maxBlockDepth(fn.Body)
		if depth > maxDepth {
			pos := fset.Position(fn.Pos())
			fmt.Fprintf(out, "%s:%d: %s has nesting depth %d (max %d)\n", path, pos.Line, fn.Name.Name, depth, maxDepth)
			bad++
		}
	}
	return bad
}

func checkFile(path string, maxDepth int, out io.Writer) (int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return 0, err
	}
	bad := checkImports(path, fset, f, out)
	bad += checkDepth(path, fset, f, maxDepth, out)
	return bad, nil
}

func run(args []string, stderr io.Writer) int {
	fsFlags := flag.NewFlagSet("codecheck", flag.ContinueOnError)
	fsFlags.SetOutput(stderr)
	maxDepth := fsFlags.Int("max-depth", defaultMaxDepth, "maximum control-flow nesting depth")
	if err := fsFlags.Parse(args); err != nil {
		return 2
	}
	roots := fsFlags.Args()
	if len(roots) == 0 {
		fmt.Fprintln(stderr, "usage: codecheck [-max-depth N] path...")
		return 2
	}
	failed := false
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			n, cerr := checkFile(p, *maxDepth, stderr)
			if cerr != nil {
				fmt.Fprintln(stderr, p+":", cerr)
				failed = true
			} else if n > 0 {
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
