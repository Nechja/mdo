package ui

import "testing"

func TestTerminalSafeTextDropsControlsThatCouldEndATitle(t *testing.T) {
	for in, want := range map[string]string{
		"x\a\x1b]52;c;aGk=\ay.md — MDO": "x]52;c;aGk=y.md — MDO",
		"a\u009d2;evil\u009cb":          "a2;evilb",
		"left\u202eright\u2066x\u2069":  "leftrightx",
		"Notes ✎ 日本.md":                 "Notes ✎ 日本.md",
		"bad\xffbyte":                   "badbyte",
	} {
		if got := terminalSafe(in); got != want {
			t.Errorf("terminalSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
