package code_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestQC6ProjectSearchSurvivesASymlinkLoop(t *testing.T) {
	dir := project(t, map[string]string{"go.mod": "module loop\n", "pkg/a.go": "package pkg\n\nvar needle = 1\n"})
	if err := os.Symlink("..", filepath.Join(dir, "pkg", "up")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", filepath.Join(dir, "pkg", "self")); err != nil {
		t.Fatal(err)
	}
	tm := open(t, dir, "pkg/a.go", harness.Launch{})
	goTo(tm, 3, 6)
	openSearch(tm)
	tm.WaitFor("1 result in 1 file", 10*time.Second)
}

func TestQC6ProjectSearchStaysFastWhenEveryLineMatches(t *testing.T) {
	files := map[string]string{"go.mod": "module many\n", "dense.txt": strings.Repeat("needle\n", 3000)}
	for i := range 400 {
		files["pkg/f"+itoa(i)+".go"] = "package pkg\n\nvar needle = 1\n"
	}
	tm := open(t, project(t, files), "pkg/f0.go", harness.Launch{})
	openSearch(tm)
	tm.Type("needle")
	tm.WaitFor("3400 results in 401 files", 15*time.Second)
}
