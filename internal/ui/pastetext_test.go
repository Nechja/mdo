package ui

import "testing"

func TestCleanPastedTextKeepsTextAndDropsTerminalControls(t *testing.T) {
	cases := map[string]string{
		"plain\ttabs\nlines":                 "plain\ttabs\nlines",
		"windows\r\nlines\rold mac":          "windows\nlines\nold mac",
		"\x1b[31mred\x1b[0m text":            "red text",
		"title\x1b]0;evil\x07 after":         "title after",
		"link\x1b]8;;http://x\x1b\\here":     "linkhere",
		"bell\x07nul\x00del\x7fc1\u0085done": "bellnuldelc1done",
		"bad\xffutf8 é 日本 👩‍👩‍👧":             "badutf8 é 日本 👩‍👩‍👧",
		"trailing escape\x1b":                "trailing escape",
		"unterminated \x1b[12":               "unterminated ",
		"alt key \x1bx kept":                 "alt key  kept",
	}
	for in, want := range cases {
		if got := cleanPastedText(in); got != want {
			t.Errorf("cleanPastedText(%q) = %q, want %q", in, got, want)
		}
	}
}
