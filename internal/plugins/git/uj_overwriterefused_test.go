package git

import (
	"strings"
	"testing"
)

func TestUJSyncRefusedToOverwriteNamesTheFilesAndNeverAsksForACommit(t *testing.T) {
	cases := map[string][]string{
		"error: Your local changes to the following files would be overwritten by merge:\n\tnotas/lunes.md\n\tsrc/año.go\nPlease commit your changes or stash them before you merge.\nAborting": {"notas/lunes.md", "src/año.go"},
		"error: The following untracked working tree files would be overwritten by checkout:\n\tКнига.txt\nAborting":                                                                            {"Книга.txt"},
		"fatal: something went wrong": nil,
	}
	for output, files := range cases {
		got := overwriteRefused(output)
		for _, f := range files {
			if !strings.Contains(got, f) {
				t.Errorf("%q does not name %s", got, f)
			}
		}
		if strings.Contains(strings.ToLower(got), "commit") || !strings.HasPrefix(got, "Nothing changed") {
			t.Errorf("refusal must say nothing changed and never ask for a commit: %q", got)
		}
	}
}
