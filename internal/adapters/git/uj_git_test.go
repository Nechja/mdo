package git

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestInitAddRemoteAndShowCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "note.md"), "hello\n")
	r, err := New().Init(ctx, dir)
	if err != nil || r.Root != dir || r.Bare {
		t.Fatalf("init: %v %+v", err, r)
	}
	if err := r.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit(ctx, gitstate.CommitOptions{Message: "first"}); err != nil {
		t.Fatal(err)
	}
	remote := t.TempDir()
	sh(t, remote, "init", "-q", "--bare")
	if err := r.AddRemote(ctx, "origin", remote); err != nil {
		t.Fatal(err)
	}
	if got := r.Remotes(ctx); len(got) != 1 || got[0] != "origin" {
		t.Fatalf("remotes = %v", got)
	}
	log, err := r.Log(ctx, "", 1)
	if err != nil || len(log) != 1 {
		t.Fatalf("log: %v %v", err, log)
	}
	out, err := r.ShowCommit(ctx, log[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{log[0].Hash, "first", "+++ b/note.md", "+hello"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("show commit lacks %q:\n%s", want, out)
		}
	}
}
