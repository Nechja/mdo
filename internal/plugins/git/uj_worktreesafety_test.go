package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/ports"
)

type unreadableRepo struct {
	gitstate.Repo
	rev, rel string
}

func (u unreadableRepo) Show(ctx context.Context, rev, rel string) ([]byte, error) {
	if rev == u.rev && rel == u.rel {
		return nil, errInjected
	}
	return u.Repo.Show(ctx, rev, rel)
}

type refusingFS struct {
	ports.FS
	rel string
}

func (f refusingFS) WriteFileIf(p string, data []byte, unchanged func([]byte) bool) error {
	if strings.HasSuffix(filepath.ToSlash(p), f.rel) {
		return &fs.PathError{Op: "write", Path: p, Err: errInjected}
	}
	return ports.WriteFileIf(f.FS, p, data, unchanged)
}

func (f refusingFS) CreateExclusive(p string, data []byte) error {
	return ports.CreateExclusive(f.FS, p, data)
}

type keptLog struct {
	fail bool
	got  map[string][]byte
}

func (k *keptLog) keep(p string, data []byte, _ history.Reason) error {
	if k.fail {
		return errors.New("history folder is full")
	}
	if k.got == nil {
		k.got = map[string][]byte{}
	}
	k.got[p] = append([]byte(nil), data...)
	return nil
}

func (s syncScene) snapshot(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(s.mine, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == ".git" {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(s.mine, p)
			out[filepath.ToSlash(rel)] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, before, after map[string]string, when string) {
	t.Helper()
	for name, text := range before {
		if after[name] != text {
			t.Fatalf("%s: %s = %q, want %q", when, name, after[name], text)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Fatalf("%s: %s appeared", when, name)
		}
	}
}

func TestUJSyncStopsBeforeTouchingAnythingWhenGitCannotReadAFile(t *testing.T) {
	for _, c := range []struct {
		name, rev, rel string
		stage          bool
	}{
		{"committed copy", "HEAD", "notes/plan.md", false},
		{"staged copy", "", "notes/list.md", true},
		{"committed code", "HEAD", "src/calc.py", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSyncScene(t, syncStart, syncTheirs, syncDirty)
			if c.stage {
				gitIn(t, s.mine, "add", c.rel)
				putFiles(t, s.mine, map[string]string{c.rel: syncDirty[c.rel] + "- edited after staging\n"})
				s.dirty[c.rel] += "- edited after staging\n"
			}
			real, u := s.open(t)
			head := gitIn(t, s.mine, "rev-parse", "HEAD")
			before := s.snapshot(t)
			_, err := readDirty(context.Background(), unreadableRepo{Repo: real, rev: c.rev, rel: c.rel}, u, false)
			var unread *unreadError
			if !errors.As(err, &unread) || unread.rel != c.rel || unread.restored {
				t.Fatalf("read = %v, want a stop naming %s", err, c.rel)
			}
			sameTree(t, before, s.snapshot(t), c.name)
			if gitIn(t, s.mine, "rev-parse", "HEAD") != head {
				t.Fatal("HEAD moved")
			}
		})
	}
}

func TestUJSyncPutsEveryEditBackVerbatimWhenGitCannotReadTheirCopy(t *testing.T) {
	for _, rel := range []string{"notes/plan.md", "fresh.md"} {
		t.Run(rel, func(t *testing.T) {
			s := newSyncScene(t, syncStart, syncTheirs, syncDirty)
			real, u := s.open(t)
			plan, err := readDirty(context.Background(), real, u, false)
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, err = integrateWork(context.Background(), onDisk(unreadableRepo{Repo: real, rev: "HEAD", rel: rel}), plan, false)
			var unread *unreadError
			if !errors.As(err, &unread) || !unread.restored {
				t.Fatalf("sync = %v, want a stop that put the edits back", err)
			}
			s.wantDirtyBack(t, "after the failed read")
			for _, name := range []string{"notes/plan.md", "notes/list.md"} {
				if got, _ := os.ReadFile(filepath.Join(s.mine, name)); strings.Contains(string(got), "<<<<<<<") {
					t.Fatalf("%s was half merged: %q", name, got)
				}
			}
		})
	}
}

func TestUJSyncTreatsAnEmptiedUpstreamFileAsChangedNotRemoved(t *testing.T) {
	start := map[string]string{"todo.md": "- buy milk\n", "keep.md": "keep\n"}
	theirs := map[string]string{"todo.md": ""}
	mine := map[string]string{"todo.md": "- buy milk\n- call Aiyana\n"}
	s := newSyncScene(t, start, theirs, mine)
	repo, u := s.open(t)
	plan, err := readDirty(context.Background(), repo, u, false)
	if err != nil {
		t.Fatal(err)
	}
	_, res, _, err := integrateWork(context.Background(), onDisk(repo), plan, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range res.kept {
		if kept == "todo.md" {
			t.Fatalf("an emptied file was treated as removed upstream: %+v", res)
		}
	}
	got, _ := os.ReadFile(filepath.Join(s.mine, "todo.md"))
	if !strings.Contains(string(got), "call Aiyana") {
		t.Fatalf("my line was lost: %q", got)
	}
}

func TestUJSyncWriteFailingMidwayLeavesNoFileWithoutACopy(t *testing.T) {
	s := newSyncScene(t, syncStart, syncTheirs, syncDirty)
	repo, u := s.open(t)
	plan, err := readDirty(context.Background(), repo, u, false)
	if err != nil {
		t.Fatal(err)
	}
	var log keptLog
	if err := keepDirty(plan, true, log.keep); err != nil {
		t.Fatal(err)
	}
	w := worktree{repo: repo, fs: refusingFS{FS: osfs.New(s.mine), rel: "notes/list.md"}, keep: log.keep, reason: history.BeforeBulk}
	if _, _, _, err := integrateWork(context.Background(), w, plan, false); !errors.Is(err, errInjected) {
		t.Fatalf("sync = %v, want the write failure", err)
	}
	list := filepath.Join(s.mine, "notes", "list.md")
	if got, _ := os.ReadFile(list); string(got) != syncTheirs["notes/list.md"] {
		t.Fatalf("the file that failed holds %q", got)
	}
	if string(log.got[list]) != syncDirty["notes/list.md"] {
		t.Fatalf("my text for the failed file is nowhere: %q", log.got[list])
	}
	if got, _ := os.ReadFile(filepath.Join(s.mine, "notes", "plan.md")); string(got) != "# Plan\n\nIntro by Noor.\n\nMiddle.\n\nEnd by me.\n" {
		t.Fatalf("the other files were not merged: %q", got)
	}
	leftovers, _ := filepath.Glob(filepath.Join(s.mine, "notes", ".*.tmp"))
	if len(leftovers) > 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func TestUJWorkingFileWithUnknownTextIsKeptBeforeItIsReplaced(t *testing.T) {
	s := newSyncScene(t, syncStart, syncTheirs, nil)
	repo, _ := s.open(t)
	ctx := context.Background()
	marked := "# Plan\n\n<<<<<<< yours\nMine.\n=======\nTheirs.\n>>>>>>> theirs\n"
	file := filepath.Join(s.mine, "notes", "plan.md")
	if err := os.WriteFile(file, []byte(marked), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o640); err != nil {
		t.Fatal(err)
	}
	broken := &keptLog{fail: true}
	w := worktree{repo: repo, fs: osfs.New(s.mine), keep: broken.keep, reason: history.BeforeMerge}
	err := w.replace(ctx, "notes/plan.md", []byte(marked), []byte("# Plan\n\nMine.\n"))
	var unkept *unkeptError
	if !errors.As(err, &unkept) || unkept.rel != "notes/plan.md" {
		t.Fatalf("replace = %v, want a refusal", err)
	}
	if got, _ := os.ReadFile(file); string(got) != marked {
		t.Fatalf("refused write still changed the file: %q", got)
	}
	if err := w.write(ctx, "quiet.md", []byte("rewritten\n")); err != nil {
		t.Fatalf("a file git holds as is needs no copy: %v", err)
	}
	var log keptLog
	w.keep = log.keep
	if err := w.replace(ctx, "notes/plan.md", []byte(marked), []byte("# Plan\n\nMine.\n")); err != nil {
		t.Fatal(err)
	}
	if string(log.got[file]) != marked {
		t.Fatalf("the marked text was not kept: %q", log.got[file])
	}
	info, err := os.Stat(file)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o640) {
		t.Fatalf("mode = %v (%v), want 0640", info.Mode().Perm(), err)
	}
	if err := w.replace(ctx, "notes/plan.md", []byte(marked), []byte("stale\n")); !errors.Is(err, ports.ErrChangedMeanwhile) {
		t.Fatalf("a write based on stale bytes = %v", err)
	}
	if got, _ := os.ReadFile(file); !bytes.Equal(got, []byte("# Plan\n\nMine.\n")) {
		t.Fatalf("stale write changed the file: %q", got)
	}
}
