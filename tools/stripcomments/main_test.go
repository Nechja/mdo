package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckAllowsDirectivesAndFlagsComments(t *testing.T) {
	dir := t.TempDir()
	clean := filepath.Join(dir, "clean.go")
	if err := os.WriteFile(clean, []byte("//go:build linux\n\npackage p\n\nfunc F() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	example := filepath.Join(dir, "example_test.go")
	if err := os.WriteFile(example, []byte("package p\n\nfunc Example() {\n\t// Output:\n\t// hello\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := run([]string{"-check", dir}, &out); code != 0 {
		t.Fatalf("expected clean check (code 0), got %d: %s", code, out.String())
	}

	dirty := filepath.Join(dir, "dirty.go")
	if err := os.WriteFile(dirty, []byte("package p\n\n// stray comment\nfunc G() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"-check", dir}, &out); code != 1 {
		t.Fatalf("expected code 1 for dirty file, got %d", code)
	}
	if !strings.Contains(out.String(), "dirty.go:3: non-directive comment") {
		t.Fatalf("unexpected diagnostic: %s", out.String())
	}

	if code := run([]string{dir}, &out); code != 0 {
		t.Fatalf("strip failed with code %d", code)
	}
	out.Reset()
	if code := run([]string{"-check", dir}, &out); code != 0 {
		t.Fatalf("expected clean after strip, got %d: %s", code, out.String())
	}
}
