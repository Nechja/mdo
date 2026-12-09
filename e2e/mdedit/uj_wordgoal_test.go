package mdedit_test

import (
	"regexp"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

var numberedDraft = regexp.MustCompile(`\d\s+# Draft`)

func TestDailyWordGoalShowsTodaysProgressAndZenKeepsAQuietCount(t *testing.T) {
	t.Parallel()
	e := open(t, "# Draft\n\n", harness.Launch{Config: "[plugins.wordcount]\ndaily_goal = 10\n"})
	e.WaitFor("0 / 10 words today")
	e.WaitForFunc("line numbers in the gutter", func(s *rig.Screen) bool { return numberedDraft.MatchString(s.Text()) })
	e.Press("ctrl+end")
	e.Type("one two three ")
	e.WaitFor("3 / 10 words today")
	e.Press("f11")
	e.WaitGone("Ln ")
	s := e.WaitFor("3 / 10 words today")
	if numberedDraft.MatchString(s.Text()) {
		t.Fatalf("zen mode still shows line numbers:\n%s", s.Text())
	}
}
