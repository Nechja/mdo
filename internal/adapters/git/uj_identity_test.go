package git

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestUJBackupIdentityBeatsGitIdentityVariables(t *testing.T) {
	for name, value := range map[string]string{"someone else": "Pat Other", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dir, r := newRepo(t)
			for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
				t.Setenv(key, value)
			}
			email := ""
			if value != "" {
				email = "pat@example.com"
			}
			for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
				t.Setenv(key, email)
			}
			write(t, filepath.Join(dir, "a.md"), "changed\n")
			if err := r.StageAll(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Untrusted().Commit(ctx, CommitOptions{Message: "backup: now", Name: "MDO backup", Email: "mdo@localhost"}); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(sh(t, dir, "log", "-1", "--format=%an <%ae> / %cn <%ce>")); got != "MDO backup <mdo@localhost> / MDO backup <mdo@localhost>" {
				t.Fatalf("backup commit identity %q", got)
			}
		})
	}
}
