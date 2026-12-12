package widget

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func sectionedList() *List {
	l := NewList()
	l.SetRows([]Row{
		{Label: "Files", Header: true},
		{Label: "alpha"},
		{Label: "beta"},
		{Label: "Views", Header: true},
		{Label: "gamma"},
	})
	return l
}

func TestListSelectionSkipsHeadersAndWraps(t *testing.T) {
	l := sectionedList()
	var moves []int
	l.OnSelect = func(i int) { moves = append(moves, i) }
	if l.Selected() != 1 {
		t.Fatalf("initial selection %d, want first selectable row", l.Selected())
	}
	for _, name := range []string{"down", "down", "down", "up", "up", "end", "home"} {
		l.HandleKey(key(name))
	}
	if got := fmt.Sprint(moves); got != "[2 4 1 4 2 4 1]" {
		t.Fatalf("selection path %s", got)
	}
	l.SetSelected(3)
	if l.Selected() != 4 {
		t.Fatalf("selecting a header should land on the next row, got %d", l.Selected())
	}
	l.SetRows([]Row{{Label: "only header", Header: true}})
	if l.Selected() != -1 {
		t.Fatalf("header-only list selected %d", l.Selected())
	}
	l.SetRows([]Row{{Label: "a"}, {Label: "b"}})
	if l.Selected() != 0 {
		t.Fatalf("selection not restored after rows came back: %d", l.Selected())
	}
}

func TestListSetRowsClampsSelection(t *testing.T) {
	l := NewList()
	rows := make([]Row, 10)
	l.SetRows(rows)
	l.SetSelected(9)
	l.SetRows(rows[:4])
	if l.Selected() != 3 {
		t.Fatalf("selection %d after shrinking, want 3", l.Selected())
	}
}

func numberedRows(n int) []Row {
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{Label: fmt.Sprintf("row-%02d", i)}
	}
	return rows
}

func TestListScrollKeepsSelectionVisible(t *testing.T) {
	l := NewList()
	l.SetRows(numberedRows(30))
	render := func() *draw.Frame {
		f := newFrame(20, 5)
		l.Draw(f.Canvas(), true)
		return f
	}
	selectedBG := render().CellAt(0, 0).Style.BG
	assertVisible := func(step string) {
		t.Helper()
		f := render()
		label := l.Rows()[l.Selected()].Label
		_, y := rowOf(t, f, label)
		if f.CellAt(0, y).Style.BG != selectedBG {
			t.Fatalf("%s: row %q is visible but not drawn as selected", step, label)
		}
	}
	for _, step := range []string{"pgdown", "pgdown", "down", "down", "end", "down", "up", "pgup", "home"} {
		l.HandleKey(key(step))
		assertVisible(step)
	}
	if l.ScrollOffset() != 0 {
		t.Fatalf("offset %d after home", l.ScrollOffset())
	}
	f := render()
	zonesOf(f).Dispatch(draw.MouseEvent{X: 3, Y: 2, Action: draw.MouseWheel, WheelY: 1})
	if l.ScrollOffset() != 3 || l.Selected() != 0 {
		t.Fatalf("wheel should scroll without moving the selection: offset=%d selected=%d", l.ScrollOffset(), l.Selected())
	}
	if strings.Contains(render().PlainText(), "row-00") {
		t.Fatal("wheel scroll was undone by the next draw")
	}
}

func TestListRevealShowsSectionHeaderAboveFirstRow(t *testing.T) {
	l := NewList()
	rows := append([]Row{{Label: "HEAD", Header: true}}, numberedRows(20)...)
	l.SetRows(rows)
	l.HandleKey(key("end"))
	f := newFrame(20, 4)
	l.Draw(f.Canvas(), true)
	l.HandleKey(key("home"))
	f = newFrame(20, 4)
	l.Draw(f.Canvas(), true)
	if !strings.HasPrefix(f.PlainText(), " HEAD") {
		t.Fatalf("header hidden above first row:\n%s", f.PlainText())
	}
}

func TestListMouseSelectsAndDoubleClickAccepts(t *testing.T) {
	l := sectionedList()
	l.SetRows(append(l.Rows(), Row{Label: "off", Disabled: true}))
	accepted := -1
	l.OnAccept = func(i int) { accepted = i }
	f := newFrame(20, 6)
	l.Draw(f.Canvas(), true)
	z := zonesOf(f)
	press(z, 2, 3, 1)
	if l.Selected() != 1 {
		t.Fatalf("click on a header moved selection to %d", l.Selected())
	}
	press(z, 2, 4, 1)
	if l.Selected() != 4 || accepted != -1 {
		t.Fatalf("single click: selected=%d accepted=%d", l.Selected(), accepted)
	}
	press(z, 2, 4, 2)
	if accepted != 4 {
		t.Fatalf("double click accepted %d", accepted)
	}
	accepted = -1
	press(z, 2, 5, 2)
	l.HandleKey(key("enter"))
	if l.Selected() != 5 || accepted != -1 {
		t.Fatalf("disabled row: selected=%d accepted=%d", l.Selected(), accepted)
	}
	l.AcceptOnClick = true
	press(z, 2, 2, 1)
	if accepted != 2 {
		t.Fatalf("AcceptOnClick accepted %d", accepted)
	}
}

func TestListRowLayoutTruncatesLabelAndKeepsHintRightAligned(t *testing.T) {
	l := NewList()
	l.SetRows([]Row{
		{Label: "A very long label that cannot fit", Hint: "ctrl+k", Icon: "#", Positions: []int{2}},
		{Label: "日本語", Detail: "detail text that is long", Hint: "f2"},
	})
	f := newFrame(24, 2)
	l.Draw(f.Canvas(), true)
	lines := strings.Split(f.PlainText(), "\n")
	if lines[0] != " # A very long~  ctrl+k" {
		t.Fatalf("row 0: %q", lines[0])
	}
	if lines[1] != "   日本語  detail~   f2" {
		t.Fatalf("row 1: %q", lines[1])
	}
	match := f.Canvas().Style(theme.PickerMatch)
	if cell := f.CellAt(5, 0); cell.Text != "v" || cell.Style.FG != match.FG {
		t.Fatalf("match position not highlighted: %+v", cell)
	}
	if f.CellAt(6, 0).Style.FG == match.FG {
		t.Fatal("highlight leaked past the matched cluster")
	}
}

func TestButtonsMnemonicsAndCycling(t *testing.T) {
	pressed := -1
	b := &Buttons{Items: []plugin.Button{{Label: "Save"}, {Label: "Skip"}, {Label: "Cancel"}}, OnPress: func(i int) { pressed = i }}
	if b.HandleKey(typed("s")) || pressed != -1 {
		t.Fatal("ambiguous mnemonic must not press")
	}
	b.HandleKey(key("shift+tab"))
	if b.Focused() != 2 {
		t.Fatalf("shift+tab from first should wrap to last, got %d", b.Focused())
	}
	b.HandleKey(key("right"))
	b.HandleKey(key("tab"))
	b.HandleKey(key("space"))
	if pressed != 1 {
		t.Fatalf("space pressed %d", pressed)
	}
	if !b.HandleKey(typed("C")) || pressed != 2 {
		t.Fatalf("upper-case unique mnemonic pressed %d", pressed)
	}
}

func TestButtonsAreRightAlignedAndClickable(t *testing.T) {
	pressed := -1
	b := &Buttons{Items: []plugin.Button{{Label: "Yes"}, {Label: "日本"}}, OnPress: func(i int) { pressed = i }}
	f := newFrame(30, 1)
	b.Draw(f.Canvas(), true)
	if got := f.PlainText(); got != strings.Repeat(" ", 30-b.Width()+2)+"Yes      日本" {
		t.Fatalf("layout %q", got)
	}
	z := zonesOf(f)
	hover(z, 29, 0)
	if b.Focused() != 1 {
		t.Fatalf("hover focused %d", b.Focused())
	}
	press(z, 30-b.Width(), 0, 1)
	if pressed != 0 {
		t.Fatalf("click pressed %d", pressed)
	}
	if press(z, 30-b.Width()-1, 0, 1) {
		t.Fatal("click left of the buttons hit a zone")
	}
}

func TestListSetRowsKeepsAWheelScrollWhenTheSelectionStays(t *testing.T) {
	l := NewList()
	l.SetRows(numberedRows(30))
	render := func() *draw.Frame {
		f := newFrame(20, 5)
		l.Draw(f.Canvas(), true)
		return f
	}
	f := render()
	zonesOf(f).Dispatch(draw.MouseEvent{X: 3, Y: 2, Action: draw.MouseWheel, WheelY: 1})
	zonesOf(render()).Dispatch(draw.MouseEvent{X: 3, Y: 2, Action: draw.MouseWheel, WheelY: 1})
	scrolled := l.ScrollOffset()
	if scrolled == 0 {
		t.Fatal("the wheel scrolls the list")
	}
	l.SetRows(numberedRows(30))
	render()
	if l.ScrollOffset() != scrolled {
		t.Fatalf("refreshing the same rows scrolled back to the selection: offset %d, was %d", l.ScrollOffset(), scrolled)
	}
	l.SetRows(numberedRows(30))
	l.SetSelected(0)
	render()
	if l.ScrollOffset() != 0 {
		t.Fatalf("choosing a row still reveals it: offset %d", l.ScrollOffset())
	}
}
