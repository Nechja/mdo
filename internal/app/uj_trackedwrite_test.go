package app

import (
	"bytes"
	"errors"
	"testing"

	"mdoffice/internal/ports"
)

func TestUJHostFileSystemWritesOnlyOverWhatWasRead(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/Tagebuch/März.md": "erste Fassung\n"})
	fsys := f.w.TrackedFS(f.fs)
	read := []byte("erste Fassung\n")
	f.write("/vault/Tagebuch/März.md", "von außen geändert\n")
	err := ports.WriteFileIf(fsys, "/vault/Tagebuch/März.md", []byte("neu\n"), func(now []byte) bool { return bytes.Equal(now, read) })
	if !errors.Is(err, ports.ErrChangedMeanwhile) {
		t.Fatalf("write over an outside change = %v", err)
	}
	wantText(t, "disk", f.disk("/vault/Tagebuch/März.md"), "von außen geändert\n")
	if err := ports.CreateExclusive(fsys, "/vault/Tagebuch/März.md", []byte("neu\n")); err == nil {
		t.Fatal("exclusive create replaced a note")
	}
	if err := ports.CreateExclusive(fsys, "/vault/Tagebuch/April.md", []byte("neu\n")); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/Tagebuch/April.md"), "neu\n")
}
