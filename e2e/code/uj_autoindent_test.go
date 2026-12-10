package code_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestUJEnterIndentsAfterABlockOpener(t *testing.T) {
	cases := []struct {
		file, line, typed, want, notWant string
	}{
		{"shapes/area.py", "def area(w, h):", "return w", "def area(w, h):\n    return w", ""},
		{"jobs/build.rb", "items.each do |item|", "ship item", "items.each do |item|\n    ship item", ""},
		{"tools/run.sh", "for f in *.txt; do", "echo $f", "for f in *.txt; do\n    echo $f", ""},
		{"shapes/note.py", "total = 1  # note:", "print(total)", "total = 1  # note:\nprint(total)", "\n    print"},
	}
	for _, c := range cases {
		t.Run(filepath.Base(c.file), func(t *testing.T) {
			dir := project(t, map[string]string{c.file: c.line + "\n"})
			tm := open(t, dir, c.file, harness.Launch{})
			tm.WaitFor(strings.Fields(c.line)[0])
			tm.Press("end")
			tm.Press("enter")
			tm.Type(c.typed)
			tm.WaitFor(c.typed)
			tm.Press("ctrl+s")
			deadline := time.Now().Add(10 * time.Second)
			for {
				data, _ := os.ReadFile(filepath.Join(dir, c.file))
				got := string(data)
				if strings.Contains(got, c.want) && (c.notWant == "" || !strings.Contains(got, c.notWant)) {
					return
				}
				if time.Now().After(deadline) {
					t.Fatalf("%s saved as %q, want it to contain %q", c.file, got, c.want)
				}
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
}
