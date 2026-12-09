package markdown

import "testing"

func TestUJToggleTaskTreatsAnyMarkAsACheckbox(t *testing.T) {
	for in, want := range map[string]string{
		"- [/] x":    "- [x] x",
		"- [-] x":    "- [x] x",
		"- [>] x":    "- [x] x",
		"- [!] x":    "- [x] x",
		"- [x] x":    "- [ ] x",
		"- [X] x":    "- [ ] x",
		"- [ ] x":    "- [x] x",
		"  1. [?] x": "  1. [x] x",
	} {
		if got := ToggleTask(in); got != want {
			t.Errorf("ToggleTask(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUJCustomTaskStatusesTokenize(t *testing.T) {
	for line, want := range map[string]Kind{
		"- [/] doing":     KindTaskUnchecked,
		"- [!] important": KindTaskUnchecked,
		"- [-] dropped":   KindTaskChecked,
		"- [>] moved":     KindTaskChecked,
	} {
		c := NewCache(Lines([]string{line}))
		found := false
		for _, s := range c.Line(0) {
			if s.Start == 2 && s.Kind == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: no %v span at the box: %+v", line, want, c.Line(0))
		}
	}
	if got := ContinueList("- [/] doing", 11); got.Prefix != "- [ ] " {
		t.Errorf("continuing a [/] task gave %q", got.Prefix)
	}
}
