package osfs

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mdoffice/internal/ports"
)

func appendDuringWrite(t *testing.T, line string) {
	t.Helper()
	previous := beforeReplace
	t.Cleanup(func() { beforeReplace = previous })
	beforeReplace = func(target string) {
		file, err := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		file.WriteString(line)
		file.Close()
		beforeReplace = func(string) {}
	}
}

func TestCheckedWriteRefusesWhenAnotherProgramAppendsMidWrite(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"journal.md", "Протокол.txt"} {
		p := filepath.Join(dir, name)
		original := []byte("# Log\n\nSee [[Target]].\n")
		if err := os.WriteFile(p, original, 0o644); err != nil {
			t.Fatal(err)
		}
		appendDuringWrite(t, "LATE LINE\n")
		err := New(dir).WriteFileIf(name, []byte("# Log\n\nSee [[Bullseye]].\n"), func(current []byte) bool { return bytes.Equal(current, original) })
		if !errors.Is(err, ports.ErrChangedMeanwhile) {
			t.Fatalf("%s: err = %v", name, err)
		}
		if got := readBack(t, p); got != string(original)+"LATE LINE\n" {
			t.Fatalf("%s: the late line was written over: %q", name, got)
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".tmp") {
				t.Fatalf("temp file left behind: %s", e.Name())
			}
		}
	}
}

func TestCheckedWriteReplacesAnUnchangedFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.md")
	os.WriteFile(p, []byte("old\n"), 0o600)
	if err := New(dir).WriteFileIf("a.md", []byte("new\n"), func(current []byte) bool { return string(current) == "old\n" }); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, p); got != "new\n" {
		t.Fatalf("got %q", got)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode changed to %v", info.Mode())
		}
	}
}

func TestCheckedWriteRefusesAReadOnlyFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "locked.md")
	os.WriteFile(p, []byte("keep\n"), 0o444)
	if os.Getuid() == 0 {
		t.Skip("root can write read-only files")
	}
	if err := New(dir).WriteFileIf("locked.md", []byte("gone\n"), func([]byte) bool { return true }); err == nil {
		t.Fatal("a read-only file was replaced")
	}
	if got := readBack(t, p); got != "keep\n" {
		t.Fatalf("got %q", got)
	}
}
