package rig

import (
	"strings"
	"testing"
	"time"
)

func TestStylesReadBackExactly(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	scr := tm.Screen()

	plain := Cell{Width: 1, Fg: DefaultColor, Bg: DefaultColor, UnderlineColor: DefaultColor}
	with := func(change func(c *Cell)) Cell {
		c := plain
		change(&c)
		return c
	}
	samples := []struct {
		text string
		want Cell
	}{
		{"FGFG", with(func(c *Cell) { c.Fg = RGB(255, 0, 128) })},
		{"BGBG", with(func(c *Cell) { c.Bg = RGB(0, 64, 255) })},
		{"BOTH", with(func(c *Cell) { c.Fg, c.Bg = RGB(10, 20, 30), RGB(200, 210, 220) })},
		{"BOLD", with(func(c *Cell) { c.Bold = true })},
		{"ITAL", with(func(c *Cell) { c.Italic = true })},
		{"UNDR", with(func(c *Cell) { c.Underline = UnderlineSingle })},
		{"STRK", with(func(c *Cell) { c.Strike = true })},
		{"REVR", with(func(c *Cell) { c.Reverse = true })},
		{"FAIN", with(func(c *Cell) { c.Faint = true })},
		{"CURL", with(func(c *Cell) { c.Underline, c.UnderlineColor = UnderlineCurly, RGB(255, 128, 0) })},

		{"RED1", with(func(c *Cell) { c.Fg = Hex("#800000") })},
		{"IDX8", with(func(c *Cell) { c.Fg = Hex("#ff8700") })},
		{"ALLA", with(func(c *Cell) {
			c.Fg, c.Bg = RGB(1, 2, 3), RGB(250, 251, 252)
			c.Bold, c.Italic, c.Strike, c.Underline = true, true, true, UnderlineSingle
		})},
	}
	for i, sample := range samples {
		x, y, ok := scr.Find(sample.text)
		if !ok || x != 5*i || y != 5 {
			t.Fatalf("%s found at (%d,%d) ok=%t, want (%d,5)", sample.text, x, y, ok, 5*i)
		}
		for j, r := range sample.text {
			want := sample.want
			want.Content = string(r)
			if got := scr.Cell(x+j, y); got != want {
				t.Errorf("%s cell %d:\n got %+v\nwant %+v", sample.text, j, got, want)
			}
		}

		blank := plain
		blank.Content = " "
		if got := scr.Cell(x+4, y); got != blank {
			t.Errorf("cell after %s: got %+v, want a blank unstyled cell", sample.text, got)
		}
	}

	tm.ExpectCellFg(0, 5, Hex("#ff0080"))
	tm.ExpectCellFg(0, 5, RGB(250, 4, 131), 5)
	tm.ExpectCellBg(5, 5, RGB(0, 64, 255))
	tm.ExpectCellBg(0, 5, DefaultColor)
	tm.ExpectStyleAt("BOLD", func(c Cell) bool { return c.Bold && !c.Italic })
	tm.ExpectStyleAt("CURL", func(c Cell) bool {
		return c.Underline == UnderlineCurly && c.UnderlineColor == RGB(255, 128, 0)
	})
}

func TestStyleExpectationsFailWithTheCell(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		do   func(tm *Term)
		want []string
	}{
		"fg": {
			func(tm *Term) { tm.ExpectCellFg(0, 5, RGB(255, 0, 120), 7) },
			[]string{"foreground of cell (0,5) to be #ff0078 (tolerance 7)", `"F" fg=#ff0080 bg=default`},
		},
		"bg": {
			func(tm *Term) { tm.ExpectCellBg(5, 5, DefaultColor) },
			[]string{"background of cell (5,5) to be default", `"B" fg=default bg=#0040ff`},
		},
		"style": {
			func(tm *Term) { tm.ExpectStyleAt("ITAL", func(c Cell) bool { return c.Bold }) },
			[]string{`text "ITAL" to have the expected style`, `cell (20,5) is "I" fg=default bg=default italic`},
		},
		"style of absent text": {
			func(tm *Term) { tm.ExpectStyleAt("NOPE", func(c Cell) bool { return true }) },
			[]string{`the text is not on the screen`},
		},
		"cursor": {
			func(tm *Term) { tm.ExpectCursorAt(1, 1) },
			[]string{"a visible cursor at (1,1); it is at (7,7), visible"},
		},
		"title": {
			func(tm *Term) { tm.ExpectTitle("nope") },
			[]string{`the window title "nope"; it is "demoapp keys=0"`},
		},
		"clipboard": {
			func(tm *Term) { tm.ExpectClipboard("nope") },
			[]string{"the program has written nothing to it"},
		},
		"line": {
			func(tm *Term) { tm.ExpectLine(0, "nope") },
			[]string{`row 0 to be "nope"; it is "RIG DEMO"`},
		},
		"no text": {
			func(tm *Term) { tm.ExpectNoText("RIG DEMO") },
			[]string{`text "RIG DEMO" to disappear`},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := runFake(t, func(tb *fakeTB) {
				c.do(demo(tb, Options{Timeout: 300 * time.Millisecond}))
			})
			mustContain(t, f.fatal, c.want...)
			mustContain(t, f.fatal, "timed out after 300ms", "screen 120x36", "RIG DEMO")
		})
	}
}

func TestWideCells(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	scr := tm.ExpectLine(6, "wide: 日本語|😀|e\u0301|x")

	cells := []struct {
		x       int
		content string
		width   int
	}{
		{5, " ", 1},
		{6, "日", 2}, {7, "", 0},
		{8, "本", 2}, {9, "", 0},
		{10, "語", 2}, {11, "", 0},
		{12, "|", 1},
		{13, "😀", 2}, {14, "", 0},
		{15, "|", 1},
		{16, "e\u0301", 1},
		{17, "|", 1},
		{18, "x", 1},
	}
	for _, want := range cells {
		got := scr.Cell(want.x, 6)
		if got.Content != want.content || got.Width != want.width {
			t.Errorf("cell (%d,6) = %q width %d, want %q width %d", want.x, got.Content, got.Width, want.content, want.width)
		}
	}

	for text, wantX := range map[string]int{"日本語": 6, "語|": 10, "😀": 13, "|x": 17, "e\u0301": 16} {
		if x, y, ok := scr.Find(text); !ok || x != wantX || y != 6 {
			t.Errorf("Find(%q) = (%d,%d,%t), want (%d,6,true)", text, x, y, ok, wantX)
		}
	}

	if _, _, ok := scr.Region(0, 6, 120, 1).Find("\u0301"); ok {
		t.Error("Find located a combining mark inside a cell")
	}

	tm.ExpectCursorAt(7, 7)
	tm.Type("a日😀e\u0301")
	scr = tm.ExpectCursorAt(7+1+2+2+1, 7)
	if got := scr.Cell(8, 7); got.Content != "日" || got.Width != 2 {
		t.Errorf("typed 日 is in cell (8,7) as %q width %d", got.Content, got.Width)
	}
	if scr.CursorShape != CursorBar || scr.CursorBlink {
		t.Errorf("cursor shape = %s blink = %t, want a steady bar", scr.CursorShape, scr.CursorBlink)
	}
}

func TestFindAllAndRegion(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	scr := tm.Screen()

	got := scr.FindAll("n=0")
	want := []Pos{{14, 2}, {8, 3}, {10, 4}}
	if len(got) != len(want) {
		t.Fatalf("FindAll(n=0) = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("FindAll(n=0) = %v, want %v", got, want)
		}
	}
	if all := scr.FindAll("absent"); all != nil {
		t.Errorf("FindAll(absent) = %v", all)
	}

	region := scr.Region(5, 5, 9, 3)
	if text := region.Text(); text != "BGBG BOTH\n 日本語|😀\n:" {
		t.Errorf("Region text = %q", text)
	}
	if c := region.Cell(0, 0); c.Content != "B" || c.Bg != RGB(0, 64, 255) {
		t.Errorf("Region cell (0,0) = %v", c)
	}
	if cols, rows := region.Size(); cols != 9 || rows != 3 {
		t.Errorf("Region size = %dx%d", cols, rows)
	}

	if !region.CursorVisible || region.Cursor != (Pos{2, 2}) {
		t.Errorf("Region cursor = %v visible %t, want (2,2) visible", region.Cursor, region.CursorVisible)
	}
	if scr.Region(0, 0, 5, 5).CursorVisible {
		t.Error("a region without the cursor shows one")
	}

	if cols, rows := scr.Region(118, 34, 10, 10).Size(); cols != 2 || rows != 2 {
		t.Errorf("clipped Region size = %dx%d, want 2x2", cols, rows)
	}
}

func TestTitle(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	tm.ExpectTitle("demoapp keys=0")
	tm.Type("ab")
	tm.ExpectTitle("demoapp keys=2")
}

func TestClipboard(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Clipboard: "from the terminal"})

	tm.Type("copy me: ünï 日本")
	tm.Press("ctrl+y")
	scr := tm.ExpectClipboard("copy me: ünï 日本")
	if len(scr.Clipboard) != 1 || scr.Clipboard[0].Selection != 'c' {
		t.Fatalf("clipboard writes = %+v, want one write to the system clipboard", scr.Clipboard)
	}
	tm.Type("!")
	tm.Press("ctrl+y")
	scr = tm.ExpectClipboard("copy me: ünï 日本!")
	if len(scr.Clipboard) != 2 {
		t.Fatalf("clipboard writes = %+v, want two", scr.Clipboard)
	}

	tm.Press("ctrl+r")
	tm.WaitFor(`clip: "copy me: ünï 日本!"`)
	tm.SetClipboard("set by the test")
	tm.Press("ctrl+r")
	tm.WaitFor(`clip: "set by the test"`)
}

func TestClipboardStartsWithOptionsClipboard(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Clipboard: "from the terminal"})
	tm.Press("ctrl+r")
	tm.WaitFor(`clip: "from the terminal"`)
}

func TestEnvironment(t *testing.T) {

	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "dumb")
	t.Setenv("COLORTERM", "")
	t.Setenv("MDO_CONFIG_DIR", "/nonexistent/real/config")

	tm := demo(t, Options{})
	tm.ExpectLine(11, "env: TERM=xterm-256color COLORTERM=truecolor NO_COLOR=unset LANG=C.UTF-8")
	tm.ExpectLine(12, "home: "+tm.Home())
	tm.ExpectLine(13, "config: "+tm.ConfigDir())
	tm.ExpectLine(14, "term: profile=TrueColor bg=#000000")
	if !strings.Contains(tm.Home(), "TestEnvironment") {
		t.Errorf("home %q is not under the test's temporary directory", tm.Home())
	}

	home := t.TempDir()
	tm = demo(t, Options{Home: home, Env: []string{"LANG=de_DE.UTF-8", "NO_COLOR="}, Background: Hex("#fdf6e3")})
	tm.ExpectLine(11, "env: TERM=xterm-256color COLORTERM=truecolor NO_COLOR= LANG=de_DE.UTF-8")
	tm.ExpectLine(12, "home: "+home)
	tm.ExpectLine(13, "config: "+home+"/.config/mdo")

	tm.ExpectLine(14, "term: profile=TrueColor bg=#fdf6e3")
}

func TestStartupQueries(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	scr := tm.Screen()
	if !scr.AltScreen || !scr.BracketedPaste || scr.Mouse != MouseCellMotion || !scr.CursorVisible {
		t.Errorf("modes after start: alt=%t paste=%t mouse=%s cursor=%t", scr.AltScreen, scr.BracketedPaste, scr.Mouse, scr.CursorVisible)
	}
	out := tm.Output()
	mustContain(t, out,
		"\x1b[?2026$p",
		"\x1b[?2027$p",
		"\x1b]11;?",
		"\x1b[?u",
	)

	tm.Type("x")
	tm.ExpectLine(7, "input: x")
	mustContain(t, tm.Output(), "\x1b[?2027h", "\x1b[?2026h", "\x1b[?2026l")

	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code = %d", code)
	}
	if out := tm.Output(); !strings.HasSuffix(out, "\x1b[c") {
		t.Errorf("the output does not end with the DA1 query: %q", out[max(0, len(out)-40):])
	}
	scr = tm.Screen()
	if scr.AltScreen || scr.Mouse != MouseOff || scr.BracketedPaste || !scr.Exited {
		t.Errorf("modes after exit: alt=%t mouse=%s paste=%t exited=%t", scr.AltScreen, scr.Mouse, scr.BracketedPaste, scr.Exited)
	}
}
