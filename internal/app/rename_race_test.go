package app

import (
	"errors"
	"path"
	"slices"
	"testing"

	"mdoffice/internal/adapters/history"
	"mdoffice/internal/adapters/memfs"
)

type racingRenameFS struct {
	*memfs.FS
	race func(to string)
}

func (r *racingRenameFS) RenameNoReplace(from, to string) error {
	if race := r.race; race != nil {
		r.race = nil
		race(to)
	}
	return r.FS.RenameNoReplace(from, to)
}

func racingRenameFixture(t *testing.T, files map[string]string) (*fixture, *racingRenameFS) {
	t.Helper()
	f := historyFixture(t, files)
	racing := &racingRenameFS{FS: f.fs}
	f.w = NewWorkspace(Options{FS: racing, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: history.New(f.fs, "/state")})
	if err := f.w.ScanVault(t.Context()); err != nil {
		t.Fatal(err)
	}
	return f, racing
}

func TestRenameRefusesAFileThatAppearsAtTheTargetMeanwhile(t *testing.T) {
	cases := []struct{ from, to, outside string }{
		{"/vault/plan.md", "/vault/final.md", "written by another program\n"},
		{"/vault/plan.md", "/vault/archive/2026/plan.md", "synced from a laptop\n"},
		{"/vault/Ideen.md", "/vault/Entwürfe.md", "von außen geschrieben\n"},
	}
	for _, c := range cases {
		f, racing := racingRenameFixture(t, map[string]string{
			c.from:            "# Mine\n\nmy own words\n",
			"/vault/index.md": "See [[" + c.from[len("/vault/"):len(c.from)-3] + "]].\n",
		})
		d := f.open(c.from)
		insertAt(t, d, 2, 0, "edited ")
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		mine, index := f.disk(c.from), f.disk("/vault/index.md")
		before := len(f.w.Versions(c.from))
		racing.race = func(to string) {
			if err := f.fs.MkdirAll(path.Dir(to)); err != nil {
				t.Fatal(err)
			}
			f.write(to, c.outside)
		}
		_, err := f.w.Rename(c.from, c.to)
		if !errors.Is(err, ErrExists) {
			t.Fatalf("%s → %s: got %v, want ErrExists", c.from, c.to, err)
		}
		wantText(t, "source", f.disk(c.from), mine)
		wantText(t, "target", f.disk(c.to), c.outside)
		wantText(t, "linking note", f.disk("/vault/index.md"), index)
		if d.Path() != c.from {
			t.Errorf("open tab moved to %s", d.Path())
		}
		if _, ok := f.w.Vault().Note(c.from); !ok {
			t.Errorf("%s dropped from the index", c.from)
		}
		if got := len(f.w.Versions(c.from)); got != before {
			t.Errorf("history of %s went from %d to %d versions", c.from, before, got)
		}
		if got := f.w.Versions(c.to); len(got) != 0 {
			t.Errorf("history moved onto %s: %d versions", c.to, len(got))
		}
		if files := f.w.Files(); !slices.Contains(files, c.from) {
			t.Errorf("file list lost %s: %v", c.from, files)
		}
	}
}
