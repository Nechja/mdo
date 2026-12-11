package office_test

import (
	"fmt"
	"testing"

	"mdoffice/e2e/rig"
)

type stop struct {
	name  string
	enter func(tm *rig.Term)
	leave func(tm *rig.Term)
}

func esc(marker string) func(*rig.Term) {
	return func(tm *rig.Term) {
		tm.Press("esc")
		tm.WaitGone(marker)
	}
}

var tourStops = []stop{
	{"write", func(tm *rig.Term) { tm.WaitFor("Spelling: 1") }, func(*rig.Term) {}},
	{"completion", func(tm *rig.Term) {
		tm.Press("ctrl+end")
		tm.Type("[[")
		tm.WaitFor("▪ Launch")
	}, func(tm *rig.Term) {
		tm.Press("esc")
		tm.WaitGone("▪ Launch")
		tm.Press("backspace", "backspace", "ctrl+home")
	}},
	{"find", func(tm *rig.Term) {
		tm.Press("ctrl+r")
		tm.WaitFor("Replace   All")
		tm.Type("teh")
		tm.WaitFor("Ln 3, Col")
	}, esc("Replace   All")},
	{"palette", func(tm *rig.Term) {
		tm.Press("ctrl+k")
		tm.WaitFor("Type a command")
		tm.Type("sheet")
		tm.WaitFor("Mathlines: Open Sheet")
	}, esc("Type a command")},
	{"finder", func(tm *rig.Term) {
		tm.Press("alt+n")
		tm.WaitFor("Jump to a note by name or alias")
	}, esc("Find Anything")},
	{"graph", func(tm *rig.Term) {
		tm.Press("alt+r")
		tm.WaitFor("Local Graph")
	}, esc("Local Graph")},
	{"problems", func(tm *rig.Term) {
		tm.Press("alt+p")
		tm.WaitFor("Not in the dictionary")
	}, func(tm *rig.Term) {
		tm.Press("esc")
		tm.Press("alt+p")
		tm.WaitGone("Not in the dictionary")
	}},
	{"preferences", func(tm *rig.Term) {
		tm.Press("shift+f9")
		tm.WaitFor("Preferences")
	}, esc("Preferences")},
	{"export", func(tm *rig.Term) {
		tm.Press("ctrl+k")
		tm.WaitFor("Type a command")
		tm.Type("export…")
		tm.WaitFor("File: Export…")
		tm.Press("enter")
		tm.WaitFor("Export Budget.md")
	}, esc("Export Budget.md")},
	{"grammar-setup", func(tm *rig.Term) {
		tm.Press("f6")
		tm.WaitFor("Where should writing help run?")
	}, esc("Where should writing help run?")},
	{"menu", func(tm *rig.Term) {
		tm.Press("f10")
		tm.WaitFor("Open Recent")
		tm.Press("down", "right", "right", "right")
		tm.WaitFor("Zen Mode")
	}, esc("Zen Mode")},
	{"grid", func(tm *rig.Term) {
		goToLine(tm, "7")
		tm.Press("alt+a")
		tm.WaitFor("A2")
		tm.WaitFor("1350")
	}, func(tm *rig.Term) {
		tm.Press("ctrl+e")
		tm.WaitFor("| Month")
	}},
	{"new-drawing", func(tm *rig.Term) {
		tm.Press("ctrl+end")
		tm.Press("ctrl+k")
		tm.WaitFor("Type a command")
		tm.Type("insert drawing")
		tm.WaitFor("Insert Drawing…")
		tm.Press("enter")
		tm.WaitFor("Canvas size in pixels")
	}, func(tm *rig.Term) {}},
	{"canvas", func(tm *rig.Term) {
		tm.Press("ctrl+a")
		tm.Type("8")
		tm.Press("enter")
		tm.WaitFor("drawing")
		tm.Press("enter")
		tm.WaitFor("8×8 px")
		tm.Press("space", "down", "right", "space")
	}, func(tm *rig.Term) {
		tm.Press("ctrl+e")
		tm.WaitFor("Alt+U to paint")
	}},
	{"studio", func(tm *rig.Term) {
		tm.Press("ctrl+k")
		tm.WaitFor("Type a command")
		tm.Type("open studio")
		tm.WaitFor("Theme: Open Studio…")
		tm.Press("enter")
		tm.WaitFor("Theme Studio")
	}, esc("Theme Studio")},
	{"present", func(tm *rig.Term) {
		tm.Press("f5")
		tm.WaitFor("1 / 1")
	}, func(tm *rig.Term) {
		tm.Press("esc")
		tm.WaitFor("# Budget")
	}},
}

func TestTourOfEverySurfaceInSeveralThemesAndSizes(t *testing.T) {
	t.Parallel()
	for _, look := range []struct {
		theme      string
		cols, rows int
	}{
		{"rainbow-dark", 120, 36},
		{"lesbian-light", 120, 36},
		{"trans-dark", 80, 24},
		{"nonbinary-light", 60, 16},
	} {
		name := fmt.Sprintf("%s-%dx%d", look.theme, look.cols, look.rows)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tm := start(t, office{open: "Budget.md", cols: look.cols, rows: look.rows, config: "theme = \"" + look.theme + "\"\n[ui]\n"})
			tm.WaitFor("# Budget")
			for _, s := range tourStops {
				s.enter(tm)
				tm.SnapshotPNG(s.name)
				s.leave(tm)
			}
		})
	}
}
