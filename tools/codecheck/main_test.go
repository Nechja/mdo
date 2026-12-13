package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodecheckEnforcesCorePurityAndMaxDepth(t *testing.T) {
	dir := t.TempDir()
	coreDir := filepath.Join(dir, "internal", "core", "sample")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatal(err)
	}
	clean := filepath.Join(coreDir, "clean.go")
	if err := os.WriteFile(clean, []byte("package sample\n\nfunc OK(x int) int {\n\tif x > 0 {\n\t\treturn x\n\t}\n\treturn 0\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := run([]string{"-max-depth", "3", dir}, &out); code != 0 {
		t.Fatalf("expected clean check, got %d: %s", code, out.String())
	}

	impBad := filepath.Join(coreDir, "imp.go")
	if err := os.WriteFile(impBad, []byte("package sample\n\nimport \"os\"\n\nvar _ = os.Stdout\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"-max-depth", "3", dir}, &out); code != 1 {
		t.Fatalf("expected failure for forbidden core import, got %d", code)
	}
	if !strings.Contains(out.String(), `forbidden import "os" in internal/core`) {
		t.Fatalf("unexpected diagnostic: %s", out.String())
	}
	_ = os.Remove(impBad)

	deep := filepath.Join(coreDir, "deep.go")
	deepSrc := "package sample\n\nfunc Deep(a, b, c, d bool) {\n\tif a {\n\t\tif b {\n\t\t\tif c {\n\t\t\t\tif d {\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n}\n"
	if err := os.WriteFile(deep, []byte(deepSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"-max-depth", "3", dir}, &out); code != 1 {
		t.Fatalf("expected failure for deep nesting, got %d", code)
	}
	if !strings.Contains(out.String(), "Deep has nesting depth 4 (max 3)") {
		t.Fatalf("unexpected diagnostic: %s", out.String())
	}
}
