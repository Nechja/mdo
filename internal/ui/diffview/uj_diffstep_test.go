package diffview

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJPlaceholderKeepsKeysAndStepsUntilReplaced(t *testing.T) {
	old := lines(30, "l")
	cur := append([]string(nil), old...)
	cur[20] = "changed"
	var steps []int
	opened := -1
	opts := Options{Title: "a.ts", Old: old, New: cur, Line: -1, Position: "file 1 of 5", OnStep: func(d int) { steps = append(steps, d) }, OnOpenLine: func(l int) { opened = l }}
	v := New(opts)
	f := frameOf(140, 12)
	v.Draw(f.Canvas(), true)
	v.Placeholder("b.ts", "file 2 of 5", "Loading…", false)
	v.Draw(f.Canvas(), true)
	text := f.PlainText()
	if !strings.Contains(text, "b.ts") || !strings.Contains(text, "Loading…") || !strings.Contains(text, "file 2 of 5") || strings.Contains(text, "changed") {
		t.Fatalf("placeholder:\n%s", text)
	}
	for _, key := range []string{"n", "]", "x", "g", "esc"} {
		handled := v.HandleKey(plugin.KeyEvent{Key: key})
		if key == "esc" == handled {
			t.Fatalf("key %q handled=%v while loading", key, handled)
		}
	}
	if len(steps) != 1 || opened >= 0 {
		t.Fatalf("while loading: steps %v, opened %d", steps, opened)
	}
	opts.Title, opts.Position = "d.ts", "file 4 of 5"
	v.Replace(opts)
	if opened != 20 {
		t.Fatalf("g typed while loading should go to the change once it loads, got %d", opened)
	}
	v.Draw(f.Canvas(), true)
	text = f.PlainText()
	if !strings.Contains(text, "d.ts") || !strings.Contains(text, "change 1 of 1") || !strings.Contains(text, "file 4 of 5") || strings.Contains(text, "Loading") {
		t.Fatalf("replaced:\n%s", text)
	}
}

func TestUJEnterExpandsTheFoldNearestTheCurrentChange(t *testing.T) {
	old := lines(100, "l")
	cur := append([]string(nil), old...)
	cur[5], cur[40], cur[90] = "first", "second", "third"
	v := New(Options{Old: old, New: cur, Line: -1})
	f := frameOf(140, 31)
	v.Draw(f.Canvas(), true)
	v.HandleKey(plugin.KeyEvent{Key: "n"})
	v.HandleKey(plugin.KeyEvent{Key: "n"})
	v.Draw(f.Canvas(), true)
	if text := f.PlainText(); !strings.Contains(text, "change 3 of 3") || strings.Count(text, "unchanged lines") != 2 {
		t.Fatalf("before enter:\n%s", text)
	}
	v.HandleKey(plugin.KeyEvent{Key: "enter"})
	v.Draw(f.Canvas(), true)
	text := f.PlainText()
	if !strings.Contains(text, "change 3 of 3") || !strings.Contains(text, "third") || !strings.Contains(text, "l80") {
		t.Fatalf("after enter:\n%s", text)
	}
	if strings.Contains(text, "l20") {
		t.Fatalf("enter expanded the first fold on screen instead of the nearest:\n%s", text)
	}
}

func TestUJStepPastTheLastFileWhileItLoadsStillEndsTheReview(t *testing.T) {
	steps := 0
	v := New(Options{Title: "a.md", Old: []string{"one"}, New: []string{"two"}, OnStep: func(int) { steps++ }})
	v.Placeholder("z.md", "file 3 of 3", "Loading…", true)
	v.HandleKey(plugin.KeyEvent{Key: "]"})
	if steps != 0 || !v.atEnd {
		t.Fatalf("] on the last file while loading stepped %d times, at end %v", steps, v.atEnd)
	}
	v.HandleKey(plugin.KeyEvent{Key: "]"})
	if steps != 1 {
		t.Fatalf("the second ] did not start over: %d", steps)
	}
}

func TestUJEndOfReviewPressedWhileLoadingSurvivesTheLoad(t *testing.T) {
	v := New(Options{Title: "a.md", Old: []string{"one"}, New: []string{"two"}, OnStep: func(int) {}})
	v.Placeholder("z.md", "file 3 of 3", "Loading…", true)
	v.HandleKey(plugin.KeyEvent{Key: "]"})
	v.Replace(Options{Title: "z.md", Old: []string{"x"}, New: []string{"y"}, OnStep: func(int) {}, AtEnd: true})
	if !v.atEnd {
		t.Fatal("the end of review was forgotten when the last file finished loading")
	}
	v.Replace(Options{Title: "b.md", Old: []string{"x"}, New: []string{"y"}, OnStep: func(int) {}})
	if v.atEnd {
		t.Fatal("another file kept the end of review")
	}
}
