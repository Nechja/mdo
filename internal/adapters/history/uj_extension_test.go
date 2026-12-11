package history

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"mdoffice/internal/adapters/osfs"
)

func TestUJHistoryFilesKeepTheNotesOwnExtension(t *testing.T) {
	cases := map[string]string{
		"/repo/src/main.go":        ".go",
		"/repo/pnpm-lock.yaml":     ".yaml",
		"/notes/Einkauf.txt":       ".txt",
		"/notes/journal.md":        ".md",
		"/repo/Makefile":           ".md",
		"/repo/odd.we ird":         ".md",
		"/notes/Version.1/plan.md": ".md",
	}
	for origin, ext := range cases {
		state := t.TempDir()
		s := New(osfs.New(state), filepath.ToSlash(state))
		if err := s.Label("k", origin); err != nil {
			t.Fatal(err)
		}
		name := "1772600767000000000.1772600760000000000-saved-2c087ccfc0cb4770"
		if err := s.Write("k", name, []byte("body\n")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(state, "history", "k", name+ext)); err != nil {
			t.Errorf("%s: no %s file: %v", origin, ext, err)
		}
		fresh := New(osfs.New(state), filepath.ToSlash(state))
		listed, _ := fresh.List("k")
		if len(listed) != 1 || listed[0].Name != name {
			t.Fatalf("%s: listed %+v", origin, listed)
		}
		if data, err := fresh.Read("k", name); err != nil || string(data) != "body\n" {
			t.Fatalf("%s: read %q %v", origin, data, err)
		}
		if err := fresh.Remove("k", name); err != nil {
			t.Fatal(err)
		}
		if listed, _ := fresh.List("k"); len(listed) != 0 {
			t.Fatalf("%s: remove left %+v", origin, listed)
		}
	}
}

func TestUJOlderMdVersionsOfOtherFilesStayReadable(t *testing.T) {
	state := t.TempDir()
	folder := filepath.Join(state, "history", "k")
	os.MkdirAll(folder, 0o700)
	old := "1772600000000000000-saved-aaaaaaaaaaaaaaaa"
	os.WriteFile(filepath.Join(folder, old+".md"), []byte("older\n"), 0o600)
	s := New(osfs.New(state), filepath.ToSlash(state))
	if err := s.Label("k", "/notes/list.txt"); err != nil {
		t.Fatal(err)
	}
	newer := "1772600900000000000-saved-bbbbbbbbbbbbbbbb"
	s.Write("k", newer, []byte("newer\n"))
	listed, _ := s.List("k")
	var names []string
	for _, v := range listed {
		names = append(names, v.Name)
	}
	sort.Strings(names)
	if len(names) != 2 || names[0] != old || names[1] != newer {
		t.Fatalf("listed %v", names)
	}
	if data, err := s.Read("k", old); err != nil || string(data) != "older\n" {
		t.Fatalf("old version %q %v", data, err)
	}
	if err := s.Move("k", "k2"); err != nil {
		t.Fatal(err)
	}
	if data, err := s.Read("k2", newer); err != nil || string(data) != "newer\n" {
		t.Fatalf("after move %q %v", data, err)
	}
}
