package osfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wantContent(t *testing.T, p, want string) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(p), err)
	}
	if string(got) != want {
		t.Errorf("%s holds %q, want %q", filepath.Base(p), got, want)
	}
}

func wantNames(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("folder holds %v, want %v", got, want)
	}
}

func withRename(t *testing.T, fn func(from, to string) error) {
	t.Helper()
	saved := renameNoReplace
	renameNoReplace = fn
	t.Cleanup(func() { renameNoReplace = saved })
}

func TestRenameNoReplaceRefusesAFileThatAppearsJustBefore(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "draft.md"), "my draft\n")
	withRename(t, func(from, to string) error {
		writeTestFile(t, to, "written elsewhere\n")
		return sysRenameNoReplace(from, to)
	})
	err := New(dir).RenameNoReplace("draft.md", "final.md")
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want fs.ErrExist", err)
	}
	wantContent(t, filepath.Join(dir, "draft.md"), "my draft\n")
	wantContent(t, filepath.Join(dir, "final.md"), "written elsewhere\n")
}

func TestRenameNoReplaceRefusesAHardLinkedCaseVariant(t *testing.T) {
	dir := t.TempDir()
	lower, upper := filepath.Join(dir, "report.md"), filepath.Join(dir, "Report.md")
	writeTestFile(t, lower, "shared\n")
	if err := os.Link(lower, upper); err != nil {
		t.Skip("no hard links here:", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "REPORT.md")); err == nil {
		t.Skip("case-insensitive file system")
	}
	err := New(dir).RenameNoReplace("report.md", "Report.md")
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v, want fs.ErrExist", err)
	}
	wantContent(t, lower, "shared\n")
	wantContent(t, upper, "shared\n")
	wantNames(t, dir, "Report.md", "report.md")
}

func TestRenameNoReplaceChangesOnlyTheCaseWhenBothNamesAreOneEntry(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "todo.md"), "list\n")
	withRename(t, func(string, string) error { return fs.ErrExist })
	saved := oneEntryUnderCases
	oneEntryUnderCases = func(from, to string) bool {
		return filepath.Base(from) == "todo.md" && filepath.Base(to) == "Todo.md"
	}
	t.Cleanup(func() { oneEntryUnderCases = saved })
	if err := New(dir).RenameNoReplace("todo.md", "Todo.md"); err != nil {
		t.Fatal(err)
	}
	wantNames(t, dir, "Todo.md")
	wantContent(t, filepath.Join(dir, "Todo.md"), "list\n")
}

func TestTwoRealEntriesAreNeverTakenForOneUnderAnotherCase(t *testing.T) {
	dir := t.TempDir()
	lower, upper, other := filepath.Join(dir, "memo.md"), filepath.Join(dir, "Memo.md"), filepath.Join(dir, "other.md")
	writeTestFile(t, lower, "a\n")
	writeTestFile(t, other, "b\n")
	if oneEntryUnderTwoCases(lower, other) {
		t.Error("different names taken for one entry")
	}
	if err := os.Link(lower, upper); err != nil {
		t.Skip("no hard links here:", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "MEMO.md")); err == nil {
		t.Skip("case-insensitive file system")
	}
	if oneEntryUnderTwoCases(lower, upper) {
		t.Error("two hard links taken for one entry")
	}
}

func TestRenameNoReplaceFallsBackToALinkForFiles(t *testing.T) {
	for _, unsupported := range []error{syscall.ENOSYS, syscall.EINVAL, errors.ErrUnsupported} {
		dir := t.TempDir()
		withRename(t, func(string, string) error { return unsupported })
		writeTestFile(t, filepath.Join(dir, "a.md"), "alpha\n")
		writeTestFile(t, filepath.Join(dir, "b.md"), "beta\n")
		if err := New(dir).RenameNoReplace("a.md", "c.md"); err != nil {
			t.Fatalf("%v: %v", unsupported, err)
		}
		wantNames(t, dir, "b.md", "c.md")
		wantContent(t, filepath.Join(dir, "c.md"), "alpha\n")
		if err := New(dir).RenameNoReplace("c.md", "b.md"); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("%v: got %v, want fs.ErrExist", unsupported, err)
		}
		wantContent(t, filepath.Join(dir, "b.md"), "beta\n")
		wantContent(t, filepath.Join(dir, "c.md"), "alpha\n")
	}
}

func TestRenameNoReplaceFallbackRefusesFolders(t *testing.T) {
	dir := t.TempDir()
	withRename(t, func(string, string) error { return syscall.ENOSYS })
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "notes", "n.md"), "kept\n")
	err := New(dir).RenameNoReplace("notes", "archive")
	if !errors.Is(err, errNoSafeRename) {
		t.Fatalf("got %v, want a refusal", err)
	}
	wantNames(t, dir, "notes")
	wantContent(t, filepath.Join(dir, "notes", "n.md"), "kept\n")
}
