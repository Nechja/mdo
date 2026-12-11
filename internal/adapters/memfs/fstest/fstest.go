package fstest

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"mdoffice/internal/ports"
)

func write(t *testing.T, f ports.FS, p, content string) {
	t.Helper()
	if err := f.WriteFile(p, []byte(content)); err != nil {
		t.Fatalf("WriteFile(%q): %v", p, err)
	}
}

func mkdir(t *testing.T, f ports.FS, p string) {
	t.Helper()
	if err := f.MkdirAll(p); err != nil {
		t.Fatalf("MkdirAll(%q): %v", p, err)
	}
}

func read(t *testing.T, f ports.FS, p string) string {
	t.Helper()
	b, err := f.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", p, err)
	}
	return string(b)
}

func walk(t *testing.T, f ports.FS, root string) []string {
	t.Helper()
	var got []string
	err := f.Walk(root, func(p string, info fs.FileInfo) error {
		if info.IsDir() {
			t.Errorf("Walk visited directory %q", p)
		}
		got = append(got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("Walk(%q): %v", root, err)
	}
	return got
}

func wantNotExist(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: got %v, want fs.ErrNotExist", what, err)
	}
}

func Run(t *testing.T, newFS func(t *testing.T) ports.FS) {
	t.Run("write then read, overwrite replaces whole content", func(t *testing.T) {
		f := newFS(t)
		write(t, f, "a.md", "a much longer first version")
		write(t, f, "a.md", "short")
		if got := read(t, f, "a.md"); got != "short" {
			t.Errorf("got %q", got)
		}
		info, err := f.Stat("a.md")
		if err != nil || info.Size() != 5 || info.IsDir() {
			t.Errorf("Stat: %v %v", info, err)
		}
	})

	t.Run("stored data is not aliased to caller buffers", func(t *testing.T) {
		f := newFS(t)
		buf := []byte("hello")
		if err := f.WriteFile("a.md", buf); err != nil {
			t.Fatal(err)
		}
		buf[0] = 'X'
		got, _ := f.ReadFile("a.md")
		got[1] = 'Y'
		if s := read(t, f, "a.md"); s != "hello" {
			t.Errorf("content changed through an aliased buffer: %q", s)
		}
	})

	t.Run("missing paths report fs.ErrNotExist", func(t *testing.T) {
		f := newFS(t)
		_, err := f.ReadFile("nope.md")
		wantNotExist(t, "ReadFile", err)
		_, err = f.Stat("nope.md")
		wantNotExist(t, "Stat", err)
		wantNotExist(t, "Remove", f.Remove("nope.md"))
		wantNotExist(t, "Rename", f.Rename("nope.md", "other.md"))
		wantNotExist(t, "Walk", f.Walk("nodir", func(string, fs.FileInfo) error { return nil }))
		wantNotExist(t, "WriteFile in missing dir", f.WriteFile("nodir/a.md", []byte("x")))
		write(t, f, "a.md", "x")
		wantNotExist(t, "Rename into missing dir", f.Rename("a.md", "nodir/a.md"))
		if read(t, f, "a.md") != "x" {
			t.Error("failed rename lost the source")
		}
	})

	t.Run("directories are not files", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "d/e")
		mkdir(t, f, "d/e")
		if info, err := f.Stat("d/e"); err != nil || !info.IsDir() {
			t.Errorf("Stat dir: %v %v", info, err)
		}
		if _, err := f.ReadFile("d"); err == nil {
			t.Error("ReadFile on a directory succeeded")
		}
		if err := f.WriteFile("d", []byte("x")); err == nil {
			t.Error("WriteFile over a directory succeeded")
		}
		write(t, f, "file", "x")
		if err := f.MkdirAll("file/sub"); err == nil {
			t.Error("MkdirAll through a file succeeded")
		}
	})

	t.Run("walk visits files in directory order and skips dot-directories", func(t *testing.T) {
		f := newFS(t)
		for _, d := range []string{"a", "a/deep", "b", ".git", ".obsidian/plugins", "b/.cache"} {
			mkdir(t, f, d)
		}
		for _, p := range []string{
			"z.md", "a.md", "a/one.md", "a/deep/two.md", "b/three.txt", ".dotfile.md",
			".git/config", ".obsidian/plugins/x.md", "b/.cache/y.md",
		} {
			write(t, f, p, p)
		}

		want := []string{".dotfile.md", "a/deep/two.md", "a/one.md", "a.md", "b/three.txt", "z.md"}
		if got := walk(t, f, ""); !slices.Equal(got, want) {
			t.Errorf("Walk(\"\")\n got %v\nwant %v", got, want)
		}
		if got := walk(t, f, "."); !slices.Equal(got, want) {
			t.Errorf("Walk(\".\")\n got %v\nwant %v", got, want)
		}
		if got, want := walk(t, f, "a"), []string{"a/deep/two.md", "a/one.md"}; !slices.Equal(got, want) {
			t.Errorf("Walk(\"a\")\n got %v\nwant %v", got, want)
		}
		for _, p := range walk(t, f, "") {
			if read(t, f, p) != p {
				t.Errorf("walk path %q does not read back its file", p)
			}
		}
	})

	t.Run("walk leaves no temp files behind after writes", func(t *testing.T) {
		f := newFS(t)
		write(t, f, "a.md", "1")
		write(t, f, "a.md", "2")
		if got := walk(t, f, ""); !slices.Equal(got, []string{"a.md"}) {
			t.Errorf("got %v", got)
		}
	})

	t.Run("walk callback errors", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "a")
		mkdir(t, f, "b")
		for _, p := range []string{"a/1.md", "a/2.md", "b/1.md", "c.md"} {
			write(t, f, p, "x")
		}
		boom := errors.New("boom")
		var seen []string
		err := f.Walk("", func(p string, _ fs.FileInfo) error {
			seen = append(seen, p)
			if p == "a/2.md" {
				return boom
			}
			return nil
		})
		if err != boom || !slices.Equal(seen, []string{"a/1.md", "a/2.md"}) {
			t.Errorf("error: got err=%v seen=%v", err, seen)
		}

		seen = nil
		err = f.Walk("", func(p string, _ fs.FileInfo) error {
			seen = append(seen, p)
			if p == "a/1.md" {
				return fs.SkipDir
			}
			return nil
		})
		if err != nil || !slices.Equal(seen, []string{"a/1.md", "b/1.md", "c.md"}) {
			t.Errorf("SkipDir: got err=%v seen=%v", err, seen)
		}

		seen = nil
		err = f.Walk("", func(p string, _ fs.FileInfo) error {
			seen = append(seen, p)
			return fs.SkipAll
		})
		if err != nil || len(seen) != 1 {
			t.Errorf("SkipAll: got err=%v seen=%v", err, seen)
		}
	})

	t.Run("rename moves and replaces", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "dir")
		write(t, f, "a.md", "A")
		write(t, f, "dir/b.md", "B")
		if err := f.Rename("a.md", "dir/b.md"); err != nil {
			t.Fatal(err)
		}
		if got := read(t, f, "dir/b.md"); got != "A" {
			t.Errorf("target holds %q", got)
		}
		_, err := f.Stat("a.md")
		wantNotExist(t, "old path after rename", err)
		if got := walk(t, f, ""); !slices.Equal(got, []string{"dir/b.md"}) {
			t.Errorf("walk after rename: %v", got)
		}
	})

	t.Run("rename directory moves its files", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "old/sub")
		write(t, f, "old/a.md", "A")
		write(t, f, "old/sub/b.md", "B")
		write(t, f, "older.md", "C")
		if err := f.Rename("old", "new"); err != nil {
			t.Fatal(err)
		}
		if got, want := walk(t, f, ""), []string{"new/a.md", "new/sub/b.md", "older.md"}; !slices.Equal(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})

	t.Run("rename without replacing refuses a file already there", func(t *testing.T) {
		f := newFS(t)
		write(t, f, "mine.md", "mine")
		write(t, f, "theirs.md", "theirs")
		if err := ports.RenameNoReplace(f, "mine.md", "theirs.md"); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("got %v, want fs.ErrExist", err)
		}
		if got := read(t, f, "mine.md"); got != "mine" {
			t.Errorf("source holds %q", got)
		}
		if got := read(t, f, "theirs.md"); got != "theirs" {
			t.Errorf("target holds %q", got)
		}
	})

	t.Run("rename without replacing moves into a free name", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "dir")
		write(t, f, "a.md", "A")
		if err := ports.RenameNoReplace(f, "a.md", "dir/b.md"); err != nil {
			t.Fatal(err)
		}
		if got := walk(t, f, ""); !slices.Equal(got, []string{"dir/b.md"}) {
			t.Errorf("walk after rename: %v", got)
		}
		if got := read(t, f, "dir/b.md"); got != "A" {
			t.Errorf("target holds %q", got)
		}
	})

	t.Run("rename without replacing moves a directory", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "old/sub")
		write(t, f, "old/a.md", "A")
		write(t, f, "old/sub/b.md", "B")
		if err := ports.RenameNoReplace(f, "old", "new"); err != nil {
			t.Fatal(err)
		}
		if got, want := walk(t, f, ""), []string{"new/a.md", "new/sub/b.md"}; !slices.Equal(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})

	t.Run("rename without replacing refuses an empty directory already there", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "old")
		mkdir(t, f, "taken")
		write(t, f, "old/a.md", "A")
		if err := ports.RenameNoReplace(f, "old", "taken"); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("got %v, want fs.ErrExist", err)
		}
		if got := walk(t, f, ""); !slices.Equal(got, []string{"old/a.md"}) {
			t.Errorf("walk after refusal: %v", got)
		}
	})

	t.Run("rename without replacing changes only the case", func(t *testing.T) {
		f := newFS(t)
		write(t, f, "note.md", "body")
		if err := ports.RenameNoReplace(f, "note.md", "Note.md"); err != nil {
			t.Fatal(err)
		}
		if got := walk(t, f, ""); !slices.Equal(got, []string{"Note.md"}) {
			t.Errorf("walk after case rename: %v", got)
		}
		if got := read(t, f, "Note.md"); got != "body" {
			t.Errorf("renamed file holds %q", got)
		}
	})

	t.Run("remove", func(t *testing.T) {
		f := newFS(t)
		mkdir(t, f, "d")
		write(t, f, "d/a.md", "x")
		if err := f.Remove("d"); err == nil {
			t.Error("removed a non-empty directory")
		}
		if err := f.Remove("d/a.md"); err != nil {
			t.Fatal(err)
		}
		_, err := f.ReadFile("d/a.md")
		wantNotExist(t, "read after remove", err)
		if err := f.Remove("d"); err != nil {
			t.Errorf("remove empty dir: %v", err)
		}
	})
}
