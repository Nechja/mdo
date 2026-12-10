package diffview

import (
	"strings"
	"testing"
)

func headerBlock(v *View, w int) string {
	f := frameOf(w, 8)
	v.Draw(f.Canvas(), true)
	lines := strings.SplitN(f.PlainText(), "\n", 3)
	return lines[0] + "\n" + lines[1]
}

func threeChanges(before, after string) *View {
	noop := func(Change) {}
	return New(Options{
		Title: "plan.md", Before: before, After: after,
		Old: []string{"a", "x", "b", "x", "c", "x"}, New: []string{"A", "x", "B", "x", "C", "x"}, Line: -1, Prose: true,
		OnOpenLine: func(int) {}, OnOpenTab: func() {}, OnCopy: func(string) {}, Path: "plan.md",
		Actions: []Action{{Key: "b", Label: "take back", Run: noop}, {Key: "ctrl+z", Run: noop}, {Key: "a", Label: "keep both", Run: noop}, {Key: "r", Label: "restore all", Minor: true, Run: noop}},
	})
}

func TestUJEightyColumnHeaderKeepsTheCoreActions(t *testing.T) {
	for _, labels := range [][2]string{{"Saved", "Now"}, {"Last commit", "Working copy"}, {"Theirs (from disk)", "Yours"}} {
		v := threeChanges(labels[0], labels[1])
		got := headerBlock(v, 80)
		for _, want := range []string{"plan.md", "n/p next/prev", "b take back", "a keep both", "Esc close"} {
			if !strings.Contains(got, want) {
				t.Errorf("%v at 80 columns lacks %q:\n%s", labels, want, got)
			}
		}
	}
}

func TestUJEightyColumnConflictHeaderKeepsUseKeepAndBoth(t *testing.T) {
	noop := func(Change) {}
	v := New(Options{
		Title: "list.md", Before: "Theirs (from disk)", After: "Yours",
		Old: []string{"a", "x", "b", "x", "c", "x"}, New: []string{"A", "x", "B", "x", "C", "x"}, Line: -1, Prose: true,
		OnOpenLine: func(int) {}, OnOpenTab: func() {}, OnCopy: func(string) {}, Path: "list.md",
		Actions: []Action{{Key: "u", Label: "use theirs", Run: noop}, {Key: "ctrl+z", Run: noop}, {Key: "k", Label: "keep yours", Run: noop}, {Key: "a", Label: "keep both", Run: noop}},
	})
	got := headerBlock(v, 80)
	if !strings.Contains(got, "list.md · Theirs (from disk) → Yours") {
		t.Errorf("conflict header at 80 columns lacks its title:\n%s", got)
	}
	for _, want := range [][]string{{"change 1 of 3"}, {"n/p next/prev"}, {"u use theirs", "u theirs"}, {"k keep yours", "k yours"}, {"a keep both", "a both"}, {"Esc close"}} {
		if !hasHint(got, want...) {
			t.Errorf("conflict header at 80 columns lacks the hint %q:\n%s", want[0], got)
		}
	}
}

func hasHint(header string, forms ...string) bool {
	for _, line := range strings.Split(header, "\n") {
		for _, part := range strings.Split(line, "·") {
			for _, form := range forms {
				if strings.TrimSpace(part) == form {
					return true
				}
			}
		}
	}
	return false
}
