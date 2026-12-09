package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/ui/draw"
)

func TestInputEditsByGraphemeCluster(t *testing.T) {
	in := NewInput()
	var changes []string
	in.OnChange = func(v string) { changes = append(changes, v) }
	for _, text := range []string{"日", "é", "👨‍👩‍👧", "x"} {
		in.HandleKey(typed(text))
	}
	in.HandleKey(key("left"))
	in.HandleKey(key("backspace"))
	if got := in.Value(); got != "日éx" {
		t.Fatalf("backspace over family emoji: %q", got)
	}
	in.HandleKey(key("backspace"))
	if got := in.Value(); got != "日x" {
		t.Fatalf("backspace over combining sequence: %q", got)
	}
	in.HandleKey(key("home"))
	in.HandleKey(key("delete"))
	if got := in.Value(); got != "x" {
		t.Fatalf("delete wide char: %q", got)
	}
	if len(changes) != 7 || changes[len(changes)-1] != "x" {
		t.Fatalf("OnChange calls: %q", changes)
	}
}

func TestInputSelectionIsReplacedAndCollapses(t *testing.T) {
	in := NewInput()
	in.SetValue("héllo wörld")
	in.HandleKey(key("shift+left"))
	in.HandleKey(key("shift+left"))
	if got := in.SelectedText(); got != "ld" {
		t.Fatalf("selected %q", got)
	}
	in.HandleKey(typed("k"))
	if got := in.Value(); got != "héllo wörk" {
		t.Fatalf("typing over selection: %q", got)
	}
	in.HandleKey(key("ctrl+shift+left"))
	in.HandleKey(key("left"))
	if start, end := in.Selection(); start != end || in.Cursor() != len("héllo ") {
		t.Fatalf("left should collapse to selection start, cursor=%d sel=%d..%d", in.Cursor(), start, end)
	}
	in.HandleKey(key("shift+home"))
	in.HandleKey(key("backspace"))
	if got := in.Value(); got != "wörk" {
		t.Fatalf("backspace with selection: %q", got)
	}
	in.HandleKey(key("ctrl+a"))
	in.HandleKey(typed("z"))
	if got := in.Value(); got != "z" {
		t.Fatalf("select all then type: %q", got)
	}
}

func TestInputWordDeletion(t *testing.T) {
	for _, name := range []string{"ctrl+h", "ctrl+backspace", "alt+backspace", "ctrl+w"} {
		in := NewInput()
		in.SetValue("naïve café  ")
		in.HandleKey(key(name))
		if got := in.Value(); got != "naïve " {
			t.Errorf("%s: %q", name, got)
		}
	}
	in := NewInput()
	in.SetValue("one two.three")
	in.HandleKey(key("home"))
	in.HandleKey(key("ctrl+delete"))
	if got := in.Value(); got != " two.three" {
		t.Fatalf("ctrl+delete: %q", got)
	}
	in.HandleKey(key("ctrl+right"))
	in.HandleKey(key("ctrl+right"))
	in.HandleKey(key("ctrl+u"))
	if got := in.Value(); got != "three" {
		t.Fatalf("ctrl+u after two word moves: %q", got)
	}
}

func TestInputIgnoresKeysItDoesNotOwn(t *testing.T) {
	in := NewInput()
	in.SetValue("abc")
	for _, e := range []struct{ k, text string }{{"enter", ""}, {"esc", ""}, {"up", ""}, {"down", ""}, {"tab", "\t"}, {"ctrl+s", ""}, {"alt+x", "x"}, {"f5", ""}} {
		ev := key(e.k)
		ev.Text = e.text
		if in.HandleKey(ev) {
			t.Errorf("%s was consumed", e.k)
		}
	}
	if in.Value() != "abc" {
		t.Fatalf("value changed to %q", in.Value())
	}
}

func TestInputPasteKeepsFirstLineWithoutControlCharacters(t *testing.T) {
	in := NewInput()
	in.SetValue("ab")
	in.HandleKey(key("left"))
	if !in.HandlePaste("x\ty\x1b\x07z\r\nsecond line") {
		t.Fatal("paste not consumed")
	}
	if got := in.Value(); got != "ax yzb" {
		t.Fatalf("pasted value %q", got)
	}
	if in.HandlePaste("\nonly later lines") {
		t.Fatal("paste with empty first line should be a no-op")
	}
}

func TestInputScrollsToKeepCursorVisible(t *testing.T) {
	in := NewInput()
	in.Prefix = "> "
	in.SetValue("0123456789日本語の長いテキストabcdef")
	draw := func() *draw.Frame {
		f := newFrame(12, 1)
		in.Draw(f.Canvas(), true)
		return f
	}
	f := draw()
	if cur := f.Cursor(); !cur.Visible || cur.X < 2 || cur.X > 11 {
		t.Fatalf("cursor at end not visible: %+v", cur)
	}
	if text := f.PlainText(); !strings.HasPrefix(text, "> ") || !strings.HasSuffix(text, "abcdef") {
		t.Fatalf("end of value not shown: %q", text)
	}
	for range 8 {
		in.HandleKey(key("left"))
		if cur := draw().Cursor(); !cur.Visible || cur.X < 2 || cur.X > 11 {
			t.Fatalf("cursor left the field: %+v", cur)
		}
	}
	in.HandleKey(key("home"))
	f = draw()
	if cur := f.Cursor(); cur.X != 2 {
		t.Fatalf("cursor at home should sit after the prefix: %+v", cur)
	}
	if text := f.PlainText(); text != "> 0123456789" {
		t.Fatalf("start of value not shown: %q", text)
	}
	in.HandleKey(key("end"))
	in.HandleKey(key("ctrl+u"))
	if cur := draw().Cursor(); cur.X != 2 {
		t.Fatalf("stale scroll after clearing: %+v", cur)
	}
}

func TestInputMouseClickDragAndDoubleClick(t *testing.T) {
	in := NewInput()
	in.Prefix = "> "
	in.SetValue("日本 hello wörld")
	f := newFrame(30, 1)
	in.Draw(f.Canvas(), true)
	z := zonesOf(f)
	press(z, 5, 0, 1)
	if in.Cursor() != len("日") {
		t.Fatalf("click inside the second wide char should land before it, cursor=%d", in.Cursor())
	}
	press(z, 7, 0, 1)
	z.Dispatch(draw.MouseEvent{X: 12, Y: 0, Action: draw.MouseDrag, Button: draw.ButtonLeft})
	z.Dispatch(draw.MouseEvent{X: 12, Y: 0, Action: draw.MouseRelease, Button: draw.ButtonLeft})
	if got := in.SelectedText(); got != "hello" {
		t.Fatalf("drag selected %q", got)
	}
	press(z, 15, 0, 2)
	if got := in.SelectedText(); got != "wörld" {
		t.Fatalf("double-click selected %q", got)
	}
	press(z, 0, 0, 1)
	if in.Cursor() != 0 {
		t.Fatalf("click on the prefix should move to the start, cursor=%d", in.Cursor())
	}
}

func TestInputHighlightsSelectionOnlyOverSelectedCells(t *testing.T) {
	in := NewInput()
	in.SetValue("a日b")
	in.HandleKey(key("left"))
	in.HandleKey(key("shift+left"))
	f := newFrame(10, 1)
	in.Draw(f.Canvas(), true)
	plain, selected := f.CellAt(0, 0).Style.BG, f.CellAt(1, 0).Style.BG
	if plain == selected {
		t.Fatal("selection is not highlighted")
	}
	if f.CellAt(2, 0).Style.BG != selected || f.CellAt(3, 0).Style.BG != plain {
		t.Fatal("selection highlight does not cover exactly the wide character")
	}
}

func TestInputUndoRedoRestoreTextAndSelection(t *testing.T) {
	in := NewInput()
	for _, r := range "zen mode" {
		in.HandleKey(typed(string(r)))
	}
	in.HandleKey(key("ctrl+a"))
	if text, ok := in.CopyText(true); !ok || text != "zen mode" || in.Value() != "" {
		t.Fatalf("cut: %q %v value %q", text, ok, in.Value())
	}
	in.HandleKey(key("ctrl+z"))
	if lo, hi := in.Selection(); in.Value() != "zen mode" || lo != 0 || hi != 8 {
		t.Fatalf("undo restores the text and the selection: %q %d..%d", in.Value(), lo, hi)
	}
	in.HandleKey(key("ctrl+y"))
	if in.Value() != "" {
		t.Fatalf("redo: %q", in.Value())
	}
	in.HandleKey(key("ctrl+z"))
	in.HandleKey(key("ctrl+z"))
	if in.Value() != "zen " {
		t.Fatalf("typing is undone a word at a time: %q", in.Value())
	}
	in.HandleKey(key("ctrl+z"))
	in.HandleKey(key("ctrl+z"))
	in.HandleKey(key("ctrl+z"))
	if in.Value() != "" || in.Undo() {
		t.Fatalf("undo stops at the start: %q", in.Value())
	}
	if _, ok := in.CopyText(false); ok {
		t.Fatal("nothing selected, nothing copied")
	}
}
