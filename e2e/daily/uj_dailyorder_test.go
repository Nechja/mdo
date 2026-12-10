package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func earlyDecemberNotes(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, day := range []string{"12-01-2026", "12-02-2026", "12-03-2026", "12-04-2026"} {
		harness.WriteFile(t, filepath.Join(dir, "Daily", day+".md"), "# "+day+"\n")
	}
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	return dir
}

func keptFormat(dir string) string {
	data, _ := os.ReadFile(filepath.Join(dir, ".mdo"))
	_, rest, ok := strings.Cut(string(data), "format = \"")
	if !ok {
		return ""
	}
	format, _, _ := strings.Cut(rest, "\"")
	return format
}

func TestUJDailyAmbiguousDatesFollowTheLocaleAndOfferTheOtherOrder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		locale, first, other string
		pickOther            bool
	}{
		{"en_US.UTF-8", "MM-DD-YYYY", "DD-MM-YYYY", false},
		{"en_GB.UTF-8", "DD-MM-YYYY", "MM-DD-YYYY", false},
		{"en_US.UTF-8", "MM-DD-YYYY", "DD-MM-YYYY", true},
	}
	for _, c := range cases {
		dir := earlyDecemberNotes(t)
		tm := start(t, harness.Launch{Dir: dir, Home: t.TempDir(), Args: []string{"Home.md"}, Cols: 140, Env: []string{"LC_ALL=" + c.locale}})
		tm.WaitFor("# Home")
		tm.Press("alt+shift+d")
		tm.WaitFor("(4 notes, " + c.first + ")?")
		tm.WaitFor("(" + c.other + ")")
		want := c.first
		if c.pickOther {
			want = c.other
			tm.ClickText("Use Daily/ (" + c.other + ")")
		} else {
			tm.Press("enter")
		}
		tm.WaitForFunc(".mdo keeps "+want, func(*rig.Screen) bool { return keptFormat(dir) == want })
		harness.Quit(t, tm)
	}
}
