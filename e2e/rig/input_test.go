package rig

import (
	"fmt"
	"hash/crc32"
	"strings"
	"testing"
	"time"
)

type keyCase struct {
	press string

	want string
}

func commonKeys() []keyCase {
	keys := []keyCase{
		{press: "enter"}, {press: "tab"}, {press: "backspace"}, {press: "space"}, {press: "esc"},
		{press: "delete"}, {press: "insert"},
		{press: "up"}, {press: "down"}, {press: "left"}, {press: "right"},
		{press: "home"}, {press: "end"}, {press: "pgup"}, {press: "pgdown"},
		{press: "shift+tab"},
		{press: "a"}, {press: "+"}, {press: "é"}, {press: "A", want: "shift+a"}, {press: "shift+a"},
		{press: "alt+x"}, {press: "alt+é"}, {press: "alt+shift+a"}, {press: "ctrl+alt+a"},
		{press: "alt+enter"}, {press: "alt+backspace"}, {press: "alt+space"}, {press: "alt+tab"}, {press: "alt+shift+tab"},
		{press: "ctrl+space"}, {press: "ctrl+]"}, {press: "ctrl+\\"}, {press: "ctrl+^"}, {press: "ctrl+_"},

		{press: "escape", want: "esc"}, {press: "return", want: "enter"}, {press: "PgDn", want: "pgdown"},
		{press: "Shift+Ctrl+Left", want: "ctrl+shift+left"}, {press: " ", want: "space"},
	}
	for i := 1; i <= 12; i++ {
		f := fmt.Sprintf("f%d", i)
		keys = append(keys, keyCase{press: f}, keyCase{press: "shift+" + f}, keyCase{press: "ctrl+" + f}, keyCase{press: "alt+" + f})
	}
	for _, key := range []string{"up", "down", "left", "right", "home", "end", "pgup", "pgdown", "delete", "insert"} {
		for _, mods := range []string{"shift+", "ctrl+", "alt+", "ctrl+shift+", "alt+shift+", "ctrl+alt+", "ctrl+alt+shift+"} {
			keys = append(keys, keyCase{press: mods + key})
		}
	}
	return keys
}

func ctrlLetters(exceptions map[rune]string) []keyCase {
	var keys []keyCase
	for c := 'a'; c <= 'z'; c++ {
		keys = append(keys, keyCase{press: "ctrl+" + string(c), want: exceptions[c]})
	}
	return keys
}

func TestKeysRoundTrip(t *testing.T) {
	t.Parallel()
	modes := []struct {
		name     string
		keyboard Keyboard
		keys     []keyCase
	}{
		{
			name:     "legacy",
			keyboard: KeyboardLegacy,
			keys: append(append(commonKeys(),

				keyCase{press: "ctrl+backspace", want: "ctrl+h"},
				keyCase{press: "ctrl+/", want: "ctrl+_"},
				keyCase{press: "ctrl+@", want: "ctrl+space"},
				keyCase{press: "ctrl+[", want: "esc"},
			), ctrlLetters(map[rune]string{'i': "tab", 'm': "enter"})...),
		},
		{
			name:     "kitty",
			keyboard: KeyboardKitty,
			keys: append(append(commonKeys(),
				keyCase{press: "ctrl+backspace"}, keyCase{press: "ctrl+/"}, keyCase{press: "ctrl+@"}, keyCase{press: "ctrl+["},
				keyCase{press: "ctrl+enter"}, keyCase{press: "shift+enter"}, keyCase{press: "ctrl+shift+enter"},
				keyCase{press: "ctrl+tab"}, keyCase{press: "ctrl+shift+tab"}, keyCase{press: "shift+backspace"},
				keyCase{press: "ctrl+shift+p"}, keyCase{press: "ctrl+shift+z"}, keyCase{press: "ctrl+alt+shift+x"},
				keyCase{press: "ctrl+1"}, keyCase{press: "ctrl+,"}, keyCase{press: "ctrl+."}, keyCase{press: "ctrl+;"},
				keyCase{press: "ctrl++"}, keyCase{press: "ctrl+P", want: "ctrl+shift+p"},
			), ctrlLetters(nil)...),
		},
	}
	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()
			tm := demo(t, Options{Args: []string{"-noactions"}, Keyboard: mode.keyboard})
			if mode.keyboard == KeyboardKitty {
				tm.WaitForFunc("the program to enable the Kitty keyboard protocol", func(s *Screen) bool { return s.KittyKeyboard == 1 })
			}
			for i, key := range mode.keys {
				want := key.want
				if want == "" {
					want = key.press
				}
				tm.Press(key.press)
				prefix, suffix := "key: "+want+" text=", fmt.Sprintf(" n=%d", i+1)
				scr, ok, _ := tm.wait(tm.s.timeout, func(s *Screen) bool {
					return strings.HasSuffix(s.Line(2), suffix)
				})
				if !ok || !strings.HasPrefix(scr.Line(2), prefix) {
					t.Fatalf("Press(%q) as key number %d: want the program to report %q, its key line is %q", key.press, i+1, want, scr.Line(2))
				}
			}
		})
	}
}

func TestEscThenKey(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Args: []string{"-noactions"}})
	for i := 0; i < 5; i++ {
		tm.Press("esc", "x", "esc", "up")
		n := 4 * (i + 1)
		tm.ExpectLine(2, fmt.Sprintf(`key: up text="" n=%d`, n))

		tm.ExpectLine(7, "input: "+strings.Repeat("x", i+1))
	}
}

func TestPressRejectsWhatItCannotSend(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		do   func(tm *Term)
		want []string
	}{
		{"text", func(tm *Term) { tm.Press("hello") }, []string{`unknown key name "hello"`, "use Type for text"}},
		{"modifier", func(tm *Term) { tm.Press("hyper+x") }, []string{`unknown modifier "hyper"`}},
		{"empty", func(tm *Term) { tm.Press("") }, []string{"names no key"}},
		{"control character", func(tm *Term) { tm.Press("\x03") }, []string{"control character"}},
		{"ctrl+shift letter", func(tm *Term) { tm.Press("ctrl+shift+p") }, []string{"no encoding in a legacy terminal", "KeyboardKitty"}},
		{"ctrl+enter", func(tm *Term) { tm.Press("ctrl+enter") }, []string{"no encoding in a legacy terminal"}},
		{"ctrl+digit", func(tm *Term) { tm.Press("ctrl+1") }, []string{"no encoding in a legacy terminal"}},
		{"shift+symbol", func(tm *Term) { tm.Press("shift+1") }, []string{"depends on the keyboard layout"}},
		{"typed escape sequence", func(tm *Term) { tm.Type("\x1b[A") }, []string{"control character", "use Press"}},
		{"typed invalid UTF-8", func(tm *Term) { tm.Type("\xff") }, []string{"not valid UTF-8"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var line string
			f := runFake(t, func(tb *fakeTB) {
				tm := demo(tb, Options{Args: []string{"-noactions"}})
				c.do(tm)

				tm.Type("z")
				line = tm.WaitFor("input: z").Line(7)
			})
			if line != "" {
				t.Fatalf("the rig carried on and sent input: %q", line)
			}
			mustContain(t, f.fatal, c.want...)

			mustContain(t, f.fatal, "RIG DEMO", "┌", "└")
		})
	}
}

func TestTypeUnicode(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	const text = "héllo wörld 日本語 😀 é ok"
	tm.Type(text)
	tm.ExpectLine(7, "input: "+text)

	tm.Type(" 👨‍👩‍👧🇩🇪")
	scr := tm.ExpectLine(7, "input: "+text+" 👨‍👩‍👧🇩🇪")
	end := 7 + 11 + 1 + 6 + 1 + 2 + 1 + 1 + 1 + 2
	if c := scr.Cell(end+1, 7); c.Content != "👨‍👩‍👧" || c.Width != 2 {
		t.Errorf("the family emoji is in cell (%d,7) as %q width %d", end+1, c.Content, c.Width)
	}
	if c := scr.Cell(end+3, 7); c.Content != "🇩🇪" || c.Width != 2 {
		t.Errorf("the flag is in cell (%d,7) as %q width %d", end+3, c.Content, c.Width)
	}
	tm.ExpectCursorAt(end+5, 7)

	tm.Type("\n")
	tm.ExpectLine(7, "input:")
	tm.Type("\t")
	tm.WaitFor(`key: tab text=""`)
}

func TestInputBeforeTheProgramIsReady(t *testing.T) {
	t.Parallel()

	tm := Start(t, Options{Cmd: Build(t, demoPkg), Args: []string{"-noactions"}})
	tm.Press("ctrl+c")
	tm.Type("early")
	tm.ExpectLine(7, "input: early")
	tm.ExpectLine(2, `key: y text="y" n=6`)
}

func TestMouse(t *testing.T) {
	t.Parallel()

	tm := Start(t, Options{Cmd: Build(t, demoPkg)})

	n := 0
	expect := func(events int, last string) {
		t.Helper()
		n += events
		tm.ExpectLine(3, fmt.Sprintf("mouse: %s n=%d", last, n))
	}

	tm.Click(5, 3)
	expect(2, "release left x=5 y=3 mod=none")
	tm.Click(0, 0)
	expect(2, "release left x=0 y=0 mod=none")
	tm.Click(119, 35)
	expect(2, "release left x=119 y=35 mod=none")
	if scr := tm.Screen(); scr.Mouse != MouseCellMotion || !scr.MouseSGR {
		t.Fatalf("mouse mode = %s, SGR = %t; want cell-motion with SGR", scr.Mouse, scr.MouseSGR)
	}
	tm.RightClick(17, 9)
	expect(2, "release right x=17 y=9 mod=none")
	tm.MiddleClick(40, 20)
	expect(2, "release middle x=40 y=20 mod=none")
	tm.DoubleClick(7, 7)
	expect(4, "release left x=7 y=7 mod=none")
	tm.TripleClick(8, 8)
	expect(6, "release left x=8 y=8 mod=none")
	tm.WaitFor(strings.Repeat("c7,7 r7,7 ", 2) + strings.TrimSpace(strings.Repeat("c8,8 r8,8 ", 3)))

	tm.Click(1, 2, Ctrl)
	expect(2, "release left x=1 y=2 mod=ctrl")
	tm.Click(1, 2, Shift)
	expect(2, "release left x=1 y=2 mod=shift")
	tm.Click(1, 2, Alt)
	expect(2, "release left x=1 y=2 mod=alt")
	tm.RightClick(3, 4, Ctrl, Shift)
	expect(2, "release right x=3 y=4 mod=ctrl+shift")
	tm.Click(3, 4, Ctrl|Alt|Shift)
	expect(2, "release left x=3 y=4 mod=ctrl+alt+shift")

	tm.MouseDown(9, 9, MouseLeft)
	expect(1, "click left x=9 y=9 mod=none")
	tm.MouseUp(10, 9, MouseLeft)
	expect(1, "release left x=10 y=9 mod=none")

	tm.Wheel(10, 5, 1)
	expect(1, "wheel wheeldown x=10 y=5 mod=none")
	tm.Wheel(10, 5, -3)
	expect(3, "wheel wheelup x=10 y=5 mod=none")
	tm.Wheel(10, 5, 2, Ctrl)
	expect(2, "wheel wheeldown x=10 y=5 mod=ctrl")
	tm.WheelH(11, 6, 1)
	expect(1, "wheel wheelright x=11 y=6 mod=none")
	tm.WheelH(11, 6, -1, Shift)
	expect(1, "wheel wheelleft x=11 y=6 mod=shift")

	tm.ClickText("paste:")
	expect(2, "release left x=0 y=4 mod=none")
	tm.ClickText("IDX8", Ctrl)
	expect(2, "release left x=55 y=5 mod=ctrl")
}

func TestDrag(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})

	tm.Drag(2, 12, 6, 12)
	tm.ExpectLine(3, "mouse: release left x=6 y=12 mod=none n=6")
	tm.ExpectLine(10, "trail: c2,12 m3,12 m4,12 m5,12 m6,12 r6,12")

	tm.Drag(8, 20, 4, 18, Shift)
	tm.ExpectLine(3, "mouse: release left x=4 y=18 mod=shift n=12")
	tm.WaitFor("c8,20 m7,19 m6,19 m5,18 m4,18 r4,18")

	tm.DragButton(MouseRight, 1, 1, 1, 3)
	tm.ExpectLine(3, "mouse: release right x=1 y=3 mod=none n=16")
	tm.WaitFor("c1,1 m1,2 m1,3 r1,3")
}

func TestMouseMoveNeedsAllMotion(t *testing.T) {
	t.Parallel()
	f := runFake(t, func(tb *fakeTB) {
		tm := demo(tb, Options{Timeout: 300 * time.Millisecond})
		tm.MouseMove(3, 3)
	})
	mustContain(t, f.fatal, "MouseMove(3, 3)", "needs mouse mode all-motion", "only enabled cell-motion")

	tm := demo(t, Options{})
	tm.Press("ctrl+t")
	tm.WaitForFunc("all-motion mouse reporting", func(s *Screen) bool { return s.Mouse == MouseAllMotion })
	tm.MouseMove(30, 15)
	tm.ExpectLine(3, "mouse: motion none x=30 y=15 mod=none n=1")
	tm.MouseMove(31, 15, Ctrl)
	tm.ExpectLine(3, "mouse: motion none x=31 y=15 mod=ctrl n=2")
}

func TestMouseFailsWhenTheProgramHasNotEnabledIt(t *testing.T) {
	t.Parallel()
	for name, do := range map[string]func(tm *Term){
		"click": func(tm *Term) { tm.Click(1, 1) },
		"drag":  func(tm *Term) { tm.Drag(1, 1, 5, 5) },
		"wheel": func(tm *Term) { tm.Wheel(1, 1, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := runFake(t, func(tb *fakeTB) {
				tm := demo(tb, Options{Timeout: 300 * time.Millisecond})
				tm.Press("ctrl+n")
				tm.WaitForFunc("mouse reporting off", func(s *Screen) bool { return s.Mouse == MouseOff })
				do(tm)
			})
			mustContain(t, f.fatal, "has not enabled mouse reporting", "modes: mouse=none")
		})
	}

	f := runFake(t, func(tb *fakeTB) {
		demo(tb, Options{}).Click(120, 3)
	})
	mustContain(t, f.fatal, "(120,3) is outside the 120x36 screen")
}

func TestPaste(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{})
	if !tm.Screen().BracketedPaste {
		t.Fatal("the demo enables bracketed paste, the rig does not see it")
	}
	const text = "first line\nsecond: ünïcödé 日本 😀\ttabbed"
	tm.Paste(text)
	scr := tm.ExpectLine(4, fmt.Sprintf("paste: %q n=1", text))

	if got := scr.Line(2); got != `key:  text="" n=0` {
		t.Errorf("the paste was also reported as keys: %q", got)
	}

	tm.Paste("a\x1b[201~b")
	tm.ExpectLine(4, `paste: "ab" n=2`)

	tm.Press("ctrl+b")
	tm.WaitForFunc("bracketed paste off", func(s *Screen) bool { return !s.BracketedPaste })
	tm.Paste("typed")
	tm.ExpectLine(7, "input: typed")
	tm.ExpectLine(4, `paste: "ab" n=2`)
}

func TestLargeInput(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Args: []string{"-noactions"}})

	var b strings.Builder
	for i := 0; b.Len() < 200_000; i++ {
		fmt.Fprintf(&b, "line %d: ünïcödé 日本語 😀\n", i)
	}
	text := b.String()
	tm.Paste(text)
	tm.WaitFor(fmt.Sprintf("bytes: paste=%d crc=%08x", len(text), crc32.ChecksumIEEE([]byte(text))))

	typed := strings.Repeat("the quick brown fox jumps over the lazy dog ", 300)
	tm.Type(typed)
	tm.WaitFor(fmt.Sprintf("typed=%08x", crc32.ChecksumIEEE([]byte(typed))), 30*time.Second)
	tm.WaitFor(fmt.Sprintf(`key: space text=" " n=%d`, len(typed)))
}

func TestFocus(t *testing.T) {
	t.Parallel()
	f := runFake(t, func(tb *fakeTB) {
		demo(tb, Options{Timeout: 300 * time.Millisecond}).Focus()
	})
	mustContain(t, f.fatal, "has not enabled focus reporting")

	tm := demo(t, Options{})
	tm.Press("ctrl+f")
	tm.WaitForFunc("focus reporting", func(s *Screen) bool { return s.FocusEvents })
	tm.Blur()
	tm.WaitFor("focus: blurred")
	tm.Focus()
	tm.WaitFor("focus: focused")
}

func TestResize(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Cols: 100, Rows: 30})
	tm.ExpectLine(1, "size: 100x30")
	if cols, rows := tm.Screen().Size(); cols != 100 || rows != 30 {
		t.Fatalf("screen size = %dx%d, want 100x30", cols, rows)
	}

	tm.Resize(60, 16)
	scr := tm.ExpectLine(1, "size: 60x16")
	if cols, rows := scr.Size(); cols != 60 || rows != 16 {
		t.Fatalf("screen size after shrinking = %dx%d, want 60x16", cols, rows)
	}

	tm.ExpectLine(0, "RIG DEMO")
	tm.ExpectLine(9, "modes: mouse=cell paste=on focus=off")

	tm.Resize(140, 45)
	tm.ExpectLine(1, "size: 140x45")
	tm.Click(139, 44)
	tm.ExpectLine(3, "mouse: release left x=139 y=44 mod=none n=2")
}
