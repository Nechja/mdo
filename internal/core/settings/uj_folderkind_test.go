package settings

import (
	"fmt"
	"testing"
)

func layout(counts map[string]int) []string {
	var files []string
	for ext, n := range counts {
		for i := range n {
			files = append(files, fmt.Sprintf("dir/file%d%s", i, ext))
		}
	}
	return files
}

func TestUJNotesAndSheetsKeepAFolderANotesFolder(t *testing.T) {
	for _, c := range []struct {
		counts map[string]int
		code   bool
	}{
		{map[string]int{".py": 4, ".md": 3}, false},
		{map[string]int{".r": 5, ".md": 2, ".csv": 2}, false},
		{map[string]int{".jl": 6, ".tsv": 4}, false},
		{map[string]int{".py": 20, ".md": 2}, true},
		{map[string]int{".rs": 3}, true},
		{map[string]int{".go": 2}, false},
		{map[string]int{".ts": 30, ".md": 6}, true},
		{map[string]int{".sh": 9, ".md": 5}, false},
		{map[string]int{".md": 40}, false},
	} {
		if got := mostlySource(layout(c.counts)); got != c.code {
			t.Errorf("%v: code %v, want %v", c.counts, got, c.code)
		}
	}
}
