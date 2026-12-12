package widget

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type menuProbe struct {
	closed    int
	dismissed int
	ran       []string
}

func (p *menuProbe) done(run func()) {
	p.closed++
	if run == nil {
		p.dismissed++
		return
	}
	run()
}

func (p *menuProbe) leaf(title string) MenuEntry {
	return MenuEntry{Title: title, Enabled: true, Run: func() { p.ran = append(p.ran, title) }}
}

func (p *menuProbe) entries() []MenuEntry {
	disabled := p.leaf("Paste")
	disabled.Enabled = false
	return []MenuEntry{
		p.leaf("Cut"),
		p.leaf("Copy"),
		{Separator: true},
		disabled,
		{Title: "Recent", Enabled: true, Submenu: func() []MenuEntry {
			return []MenuEntry{p.leaf("one.md"), {Separator: true}, p.leaf("two.md"), {Title: "More", Enabled: true, Submenu: func() []MenuEntry {
				return []MenuEntry{p.leaf("deep.md")}
			}}}
		}},
		{Separator: true},
		p.leaf("Quit"),
	}
}

func path(m *Menu) string { return fmt.Sprint(m.SelectedPath()) }

func TestMenuNavigationSkipsSeparatorsAndDisabledRowsAndWraps(t *testing.T) {
	probe := &menuProbe{}
	m := NewMenu(probe.entries(), probe.done)
	var visited []string
	for _, name := range []string{"down", "down", "down", "down", "down", "up", "up", "home", "up", "end"} {
		if !m.HandleKey(key(name)) {
			t.Fatalf("%s not consumed", name)
		}
		visited = append(visited, path(m))
	}
	if got := strings.Join(visited, ""); got != "[1][4][6][0][1][0][6][0][6][6]" {
		t.Fatalf("visited %s", got)
	}
}

func TestMenuDisabledLeafIsSkippedAndNeverChosen(t *testing.T) {
	probe := &menuProbe{}
	m := NewMenu(probe.entries(), probe.done)
	m.HandleKey(key("down"))
	m.HandleKey(key("down"))
	if path(m) != "[4]" {
		t.Fatalf("the arrows step over a disabled row, at %s", path(m))
	}
	if m.HandleKey(typed("p")) || path(m) != "[4]" {
		t.Fatalf("the mnemonic of a disabled row does nothing, at %s", path(m))
	}
	if probe.closed != 0 || len(probe.ran) != 0 {
		t.Fatalf("disabled leaf was chosen: %+v", probe)
	}
	m.HandleKey(key("up"))
	m.HandleKey(key("enter"))
	if probe.closed != 1 || fmt.Sprint(probe.ran) != "[Copy]" {
		t.Fatalf("enabled leaf: %+v", probe)
	}
}

func TestMenuSubmenuOpenCloseAndEscape(t *testing.T) {
	probe := &menuProbe{}
	m := NewMenu(probe.entries(), probe.done)
	if m.HandleKey(key("left")) || m.HandleKey(key("right")) {
		t.Fatal("left at root and right on a leaf must be left to the menu bar")
	}
	m.HandleKey(typed("r"))
	if m.Depth() != 2 || path(m) != "[4 0]" {
		t.Fatalf("unique mnemonic should open the submenu: depth=%d path=%s", m.Depth(), path(m))
	}
	m.HandleKey(key("up"))
	if !m.HandleKey(key("enter")) || m.Depth() != 3 || path(m) != "[4 3 0]" {
		t.Fatalf("enter on submenu row: depth=%d path=%s", m.Depth(), path(m))
	}
	if !m.HandleKey(key("left")) || m.Depth() != 2 {
		t.Fatalf("left should close one level, depth=%d", m.Depth())
	}
	if !m.HandleKey(key("right")) || m.Depth() != 3 {
		t.Fatalf("right should reopen, depth=%d", m.Depth())
	}
	m.HandleKey(key("esc"))
	m.HandleKey(key("esc"))
	if m.Depth() != 1 || probe.closed != 0 {
		t.Fatalf("esc should close one level at a time: depth=%d closed=%d", m.Depth(), probe.closed)
	}
	m.HandleKey(key("esc"))
	if probe.closed != 1 || probe.dismissed != 1 {
		t.Fatalf("esc at root should dismiss: %+v", probe)
	}
}

func TestMenuMnemonicUniqueSelectsAndSharedCycles(t *testing.T) {
	probe := &menuProbe{}
	m := NewMenu(probe.entries(), probe.done)
	m.HandleKey(key("end"))
	var visited []string
	for range 3 {
		if !m.HandleKey(typed("C")) {
			t.Fatal("shared mnemonic not consumed")
		}
		visited = append(visited, path(m))
	}
	if got := strings.Join(visited, ""); got != "[0][1][0]" || probe.closed != 0 {
		t.Fatalf("cycling %s closed=%d", got, probe.closed)
	}
	if m.HandleKey(typed("x")) {
		t.Fatal("unknown mnemonic consumed")
	}
	m.HandleKey(typed("q"))
	if len(probe.ran) != 0 || probe.closed != 0 {
		t.Fatalf("a unique mnemonic only selects, ran %v", probe.ran)
	}
	m.HandleKey(key("enter"))
	if fmt.Sprint(probe.ran) != "[Quit]" {
		t.Fatalf("enter after the mnemonic ran %v", probe.ran)
	}
}

func TestMenuRendersColumnsAndFlipsSubmenuAtTheRightEdge(t *testing.T) {
	probe := &menuProbe{}
	entries := probe.entries()
	entries[0].Shortcut = "ctrl+x"
	entries[1].Checkable, entries[1].Checked = true, true
	m := NewMenu(entries, probe.done)
	w, h := m.Measure(100, 100)
	f := newFrame(44, 12)
	m.HandleKey(typed("r"))
	m.DrawAt(f.Canvas(), 44-w, 0)
	lines := strings.Split(f.PlainText(), "\n")
	for row, want := range map[int]string{2: "|    Cut      ctrl+x    |", 3: "|  x Copy               |", 4: "| --------------------- |", 6: "|    Recent          >  |"} {
		if !strings.HasSuffix(lines[row], want) {
			t.Fatalf("row %d of a %dx%d menu:\n%s", row, w, h, f.PlainText())
		}
	}
	x, y := rowOf(t, f, "one.md")
	if w != 25 || h != 11 || x != 44-w-16+3 || y != 6 {
		t.Fatalf("submenu should flip left and align with its parent row, got %d,%d (w=%d h=%d)\n%s", x, y, w, h, f.PlainText())
	}
}

func TestMenuScrollsTallLevelsToKeepSelectionVisible(t *testing.T) {
	var entries []MenuEntry
	for i := range 20 {
		entries = append(entries, MenuEntry{Title: fmt.Sprintf("entry-%02d", i), Enabled: true})
	}
	m := NewMenu(entries, nil)
	render := func() *draw.Frame {
		f := newFrame(30, 6)
		m.DrawAt(f.Canvas(), 0, 0)
		return f
	}
	f := render()
	if !strings.Contains(f.PlainText(), "v") || strings.Contains(f.PlainText(), "^") {
		t.Fatalf("expected only a down hint:\n%s", f.PlainText())
	}
	for i := 1; i < 20; i++ {
		m.HandleKey(key("down"))
		rowOf(t, render(), fmt.Sprintf("entry-%02d", i))
	}
	if text := render().PlainText(); !strings.Contains(text, "^") || strings.Contains(text, "entry-00") {
		t.Fatalf("expected an up hint at the end:\n%s", text)
	}
	m.HandleKey(key("down"))
	rowOf(t, render(), "entry-00")
}

func TestMenuMouseHoverOpensSubmenusAndClickChooses(t *testing.T) {
	probe := &menuProbe{}
	m := NewMenu(probe.entries(), probe.done)
	render := func() (*draw.Frame, *draw.Zones) {
		f := newFrame(60, 12)
		m.DrawAt(f.Canvas(), 0, 0)
		return f, zonesOf(f)
	}
	f, z := render()
	x, y := rowOf(t, f, "Recent")
	hover(z, x, y)
	if m.Depth() != 2 || path(m) != "[4 -1]" {
		t.Fatalf("hover on submenu row: depth=%d path=%s", m.Depth(), path(m))
	}
	f, z = render()
	x, y = rowOf(t, f, "two.md")
	hover(z, x, y)
	hover(z, x, y)
	if path(m) != "[4 2]" {
		t.Fatalf("hover inside submenu: %s", path(m))
	}
	x, y = rowOf(t, f, "Paste")
	press(z, x, y, 1)
	if m.Depth() != 1 || probe.closed != 0 {
		t.Fatalf("click on disabled row: depth=%d closed=%d", m.Depth(), probe.closed)
	}
	if !press(z, 0, 0, 1) || probe.closed != 0 {
		t.Fatal("the menu border should swallow clicks without choosing")
	}
	if press(z, 59, 11, 1) {
		t.Fatal("menu must not register zones outside its boxes")
	}
	f, z = render()
	x, y = rowOf(t, f, "Recent")
	press(z, x, y, 1)
	f, z = render()
	x, y = rowOf(t, f, "one.md")
	press(z, x, y, 1)
	if probe.closed != 1 || fmt.Sprint(probe.ran) != "[one.md]" {
		t.Fatalf("click on leaf: %+v", probe)
	}
}

func newTestBar(probe *menuProbe) (*MenuBar, *[]string) {
	var opened []string
	b := NewMenuBar()
	b.SetMenus([]string{"File", "Edit", "Format"}, func(title string) []MenuEntry {
		opened = append(opened, title)
		return probe.entries()
	})
	return b, &opened
}

func TestMenuBarKeyboardSwitching(t *testing.T) {
	probe := &menuProbe{}
	b, opened := newTestBar(probe)
	if b.HandleKey(key("down")) {
		t.Fatal("closed bar consumed a key")
	}
	if !b.OpenByMnemonic('F') || b.OpenIndex() != 0 || b.OpenByMnemonic('q') {
		t.Fatalf("mnemonic open: index=%d", b.OpenIndex())
	}
	b.HandleKey(key("left"))
	b.HandleKey(key("right"))
	b.HandleKey(key("right"))
	if got := strings.Join(*opened, ","); got != "File,Format,File,Edit" {
		t.Fatalf("switching order %s", got)
	}
	b.HandleKey(key("down"))
	b.HandleKey(key("down"))
	b.HandleKey(key("right"))
	if b.OpenIndex() != 1 || b.Menu().Depth() != 2 {
		t.Fatalf("right on a submenu row should open it instead of switching: index=%d depth=%d", b.OpenIndex(), b.Menu().Depth())
	}
	b.HandleKey(key("right"))
	if b.OpenIndex() != 2 || b.Menu().Depth() != 1 {
		t.Fatalf("right on a leaf should switch to the next menu: index=%d depth=%d", b.OpenIndex(), b.Menu().Depth())
	}
	if !b.HandleKey(key("f7")) || !b.HandleKey(typed("x")) {
		t.Fatal("open bar must consume every key")
	}
	b.HandleKey(typed("r"))
	b.HandleKey(key("left"))
	if b.OpenIndex() != 2 || b.Menu().Depth() != 1 {
		t.Fatalf("left inside a submenu should only close it: index=%d depth=%d", b.OpenIndex(), b.Menu().Depth())
	}
	b.HandleKey(key("left"))
	if b.OpenIndex() != 1 {
		t.Fatalf("left at the root should switch to the previous menu: index=%d", b.OpenIndex())
	}
	b.HandleKey(key("esc"))
	if b.IsOpen() || b.OpenIndex() != -1 || probe.closed != 0 {
		t.Fatalf("esc: open=%v closed=%d", b.IsOpen(), probe.closed)
	}
}

func TestMenuBarRunsChosenEntryAfterClosing(t *testing.T) {
	probe := &menuProbe{}
	b, _ := newTestBar(probe)
	wasOpen := true
	b.OnRun = func(run func()) {
		wasOpen = b.IsOpen()
		run()
	}
	b.Open(2)
	b.HandleKey(key("down"))
	b.HandleKey(key("enter"))
	if wasOpen || fmt.Sprint(probe.ran) != "[Copy]" {
		t.Fatalf("wasOpen=%v ran=%v", wasOpen, probe.ran)
	}
}

func TestMenuBarMouseTogglesAndHoverSwitchesOnlyWhileOpen(t *testing.T) {
	probe := &menuProbe{}
	b, _ := newTestBar(probe)
	render := func() (*draw.Frame, *draw.Zones) {
		f := newFrame(60, 12)
		end := b.DrawTitles(f.Canvas().Sub(draw.Rect{X: 2, W: 58, H: 1}), 1)
		if end != 23 {
			t.Fatalf("endX %d", end)
		}
		b.DrawDropdown(f.Canvas())
		return f, zonesOf(f)
	}
	f, z := render()
	if got := strings.Split(f.PlainText(), "\n")[0]; got != "    File   Edit   Format" {
		t.Fatalf("titles %q", got)
	}
	if f.CellAt(4, 0).Style.Underline == draw.UnderlineNone || f.CellAt(18, 0).Style.Underline != draw.UnderlineNone || f.CellAt(19, 0).Style.Underline == draw.UnderlineNone {
		t.Fatal("File underlines F, Format cannot reuse it and underlines o")
	}
	hover(z, 12, 0)
	if b.IsOpen() {
		t.Fatal("hover opened a closed bar")
	}
	press(z, 12, 0, 1)
	if b.OpenIndex() != 1 {
		t.Fatalf("click opened %d", b.OpenIndex())
	}
	f, z = render()
	if x, y := rowOf(t, f, "+"); x != 10 || y != 1 {
		t.Fatalf("dropdown at %d,%d\n%s", x, y, f.PlainText())
	}
	hover(z, 20, 0)
	if b.OpenIndex() != 2 {
		t.Fatalf("hover switched to %d", b.OpenIndex())
	}
	_, z = render()
	press(z, 20, 0, 1)
	if b.IsOpen() {
		t.Fatal("click on the open title should close it")
	}
}

func TestMenuBarDropsTitlesThatDoNotFit(t *testing.T) {
	b, _ := newTestBar(&menuProbe{})
	f := newFrame(18, 1)
	end := b.DrawTitles(f.Canvas(), 0)
	if got := f.PlainText(); got != " File   Edit   ~" || end != 17 {
		t.Fatalf("titles %q end=%d", got, end)
	}
}

func mnemonicsOf(titles, settledFirst []string, blocked string) string {
	assigned := AssignMnemonics(titles, settledFirst, func(_ string, letter rune) bool { return strings.ContainsRune(blocked, letter) })
	out := make([]string, len(assigned))
	for i, letter := range assigned {
		out[i] = "-"
		if letter != 0 {
			out[i] = string(letter)
		}
	}
	return strings.Join(out, " ")
}

func TestMnemonicsAreDistinctAndPreferFirstLetters(t *testing.T) {
	standard := []string{"File", "Edit", "Selection", "View", "Insert", "Format", "Tools", "Go", "Help"}
	withExtras := []string{"File", "Edit", "Selection", "View", "Insert", "Format", "Tools", "Go", "Outline", "Hats", "Mathlines", "Help"}
	cases := []struct {
		name    string
		titles  []string
		settled []string
		blocked string
		want    string
	}{
		{"standard menus", standard, standard, "", "f e s v i o t g h"},
		{"a later title never takes the first letter of an earlier or later one", []string{"Find", "Help", "Fish", "Hat"}, nil, "", "f h i a"},
		{"first letters are claimed before any fallback", []string{"Mathlines", "Help", "Tools"}, nil, "ma", "l h t"},
		{"menus settled first keep their letters whatever else joins the bar", withExtras, standard, "", "f e s v i o t g u a m h"},
		{"without that priority a newcomer takes the fallback of a standard menu", withExtras, nil, "", "f e s v i r t g o h m l"},
		{"a shadowed letter is skipped", standard, standard, "g", "f e s v i o t - h"},
		{"a shadowed first letter falls back to a later one", []string{"File", "Pixels", "Deck"}, nil, "pd", "f i e"},
		{"no free letter leaves the title without a mnemonic", []string{"Go", "Og", "GO"}, nil, "", "g o -"},
		{"everything shadowed", []string{"File", "Edit"}, nil, "filedt", "- -"},
		{"non-ASCII letters and titles without letters", []string{"Ärzte", "文件", "Ä", "…", "12"}, nil, "", "ä 文 - - -"},
		{"case is folded", []string{"file", "FORMAT"}, nil, "", "f o"},
	}
	for _, tc := range cases {
		if got := mnemonicsOf(tc.titles, tc.settled, tc.blocked); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestMenuBarMnemonicsFollowWhatIsShadowed(t *testing.T) {
	probe := &menuProbe{}
	b, _ := newTestBar(probe)
	shadowed := "e"
	b.MnemonicBlocked = func(_ string, letter rune) bool { return strings.ContainsRune(shadowed, letter) }
	b.SetMenus(b.Titles(), func(string) []MenuEntry { return probe.entries() })
	if b.OpenByMnemonic('e') || !b.OpenByMnemonic('d') || b.OpenIndex() != 1 {
		t.Fatalf("Edit must answer to d while e is shadowed: open=%d", b.OpenIndex())
	}
	f := newFrame(40, 1)
	b.DrawTitles(f.Canvas(), 0)
	if f.CellAt(8, 0).Style.Underline != draw.UnderlineNone || f.CellAt(9, 0).Style.Underline == draw.UnderlineNone {
		t.Fatalf("the bar must underline d, not the shadowed e: %q", f.PlainText())
	}
	if !b.HandleKey(key("alt+o")) || b.OpenIndex() != 2 {
		t.Fatalf("alt+letter switches menus while the bar is open: open=%d", b.OpenIndex())
	}
	if !b.HandleKey(key("alt+e")) || b.OpenIndex() != 2 {
		t.Fatalf("a shadowed letter must not switch menus: open=%d", b.OpenIndex())
	}
}

func newOverflowBar(probe *menuProbe) (*MenuBar, func(width int) (*draw.Frame, *draw.Zones)) {
	b := NewMenuBar()
	b.SetMenus([]string{"File", "Edit", "View", "Tools", "Help"}, func(title string) []MenuEntry {
		return []MenuEntry{probe.leaf(title + " one"), probe.leaf(title + " two")}
	})
	return b, func(width int) (*draw.Frame, *draw.Zones) {
		f := newFrame(width, 12)
		b.DrawTitles(f.Canvas().Sub(draw.Rect{W: width, H: 1}), 0)
		b.DrawDropdown(f.Canvas())
		return f, zonesOf(f)
	}
}

func TestMenuBarOverflowListsHiddenMenusAndKeepsThemReachable(t *testing.T) {
	probe := &menuProbe{}
	b, render := newOverflowBar(probe)
	f, z := render(25)
	if got := strings.Split(f.PlainText(), "\n")[0]; got != " File   Edit   View   ~" {
		t.Fatalf("titles %q", got)
	}
	press(z, 22, 0, 1)
	f, z = render(25)
	if !b.OverflowOpen() || !strings.Contains(f.PlainText(), "Tools") || !strings.Contains(f.PlainText(), "Help") || strings.Contains(f.PlainText(), "Tools one") {
		t.Fatalf("a click on the overflow mark lists the hidden menus:\n%s", f.PlainText())
	}
	if f.CellAt(22, 0).Style != f.Canvas().Style(theme.MenuItemSelected) {
		t.Fatal("the overflow mark is highlighted while its menu is open")
	}
	x, y := rowOf(t, f, "Help")
	press(z, x, y, 1)
	f, z = render(25)
	if b.OpenTitle() != "Help" || !strings.Contains(f.PlainText(), "Help two") {
		t.Fatalf("a hidden menu opens as a submenu:\n%s", f.PlainText())
	}
	x, y = rowOf(t, f, "Help two")
	press(z, x, y, 1)
	if b.IsOpen() || fmt.Sprint(probe.ran) != "[Help two]" {
		t.Fatalf("an item of a hidden menu runs: open=%v ran=%v", b.IsOpen(), probe.ran)
	}

	b.Open(0)
	var visited []string
	for range 7 {
		b.HandleKey(key("right"))
		render(25)
		visited = append(visited, fmt.Sprintf("%s/%v/%d", b.OpenTitle(), b.OverflowOpen(), b.Menu().Depth()))
	}
	if got := strings.Join(visited, " "); got != "Edit/false/1 View/false/1 /true/1 Tools/true/2 Help/true/2 File/false/1 Edit/false/1" {
		t.Fatalf("right walks every menu, hidden ones through the overflow list: %s", got)
	}
	b.Open(0)
	b.HandleKey(key("left"))
	if !b.OverflowOpen() || b.Menu().Depth() != 1 {
		t.Fatal("left from the first menu wraps to the overflow list")
	}
	b.HandleKey(key("left"))
	if b.OpenTitle() != "View" {
		t.Fatalf("left from the overflow list opens the last visible menu, got %q", b.OpenTitle())
	}
	b.Close()
	render(25)
	if !b.OpenByMnemonic('h') || b.OpenTitle() != "Help" || !b.OverflowOpen() || b.Menu().Depth() != 2 {
		t.Fatalf("the mnemonic of a hidden menu opens it inside the overflow list: %q", b.OpenTitle())
	}
	b.HandleKey(key("down"))
	b.HandleKey(key("enter"))
	if fmt.Sprint(probe.ran) != "[Help two Help two]" {
		t.Fatalf("ran %v", probe.ran)
	}
}

func TestMenuBarOverflowFollowsTheWidth(t *testing.T) {
	b, render := newOverflowBar(&menuProbe{})
	render(60)
	b.Open(4)
	f, _ := render(60)
	if b.OverflowOpen() || b.OpenIndex() != 4 || strings.Contains(f.PlainText(), "~") {
		t.Fatalf("a wide bar shows every title:\n%s", f.PlainText())
	}
	b.HandleKey(key("down"))
	f, _ = render(25)
	if b.OverflowOpen() || b.OpenIndex() != 4 || path(b.Menu()) != "[1]" || !strings.Contains(f.PlainText(), "Help one") {
		t.Fatalf("narrowing keeps the open menu and its selection:\n%s", f.PlainText())
	}
	if x, y := rowOf(t, f, "+"); x != 9 || y != 1 || f.CellAt(22, 0).Style != f.Canvas().Style(theme.MenuItemSelected) {
		t.Fatalf("a menu whose title got hidden hangs from the highlighted overflow mark:\n%s", f.PlainText())
	}
	b.HandleKey(key("right"))
	if b.OpenTitle() != "File" {
		t.Fatalf("right from a hidden menu wraps to the first one, got %q", b.OpenTitle())
	}
	b.HandleKey(key("left"))
	if !b.OverflowOpen() || b.Menu().Depth() != 1 {
		t.Fatal("left from the first menu opens the overflow list")
	}
	render(60)
	if !b.IsOpen() || b.OverflowOpen() || b.OpenTitle() != "Tools" {
		t.Fatalf("an open overflow list turns into the menu it had selected when everything fits, got %q", b.OpenTitle())
	}
	render(25)
	b.OpenByMnemonic('t')
	b.HandleKey(key("down"))
	render(18)
	if !b.OverflowOpen() || b.OpenTitle() != "Tools" || path(b.Menu()) != "[1 1]" {
		t.Fatalf("a narrower bar keeps the hidden menu open inside a longer overflow list: %q %s", b.OpenTitle(), path(b.Menu()))
	}
	f, _ = render(60)
	if b.OverflowOpen() || b.OpenIndex() != 3 || path(b.Menu()) != "[1]" || !strings.Contains(f.PlainText(), "Tools two") {
		t.Fatalf("widening moves the hidden menu back under its own title with its selection:\n%s", f.PlainText())
	}
	f, _ = render(8)
	if !b.IsOpen() || strings.Count(f.PlainText(), "+") == 0 {
		t.Fatalf("a bar too narrow for any title still shows the open menu:\n%s", f.PlainText())
	}
}

var testEpoch = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func at(ms int) time.Time { return testEpoch.Add(time.Duration(ms) * time.Millisecond) }

func TestToastsExpireByLevel(t *testing.T) {
	ts := NewToasts()
	ts.Push(plugin.ToastInfo, "an informational toast long enough to read twice", at(0))
	ts.Push(plugin.ToastError, "error", at(0))
	steps := []struct{ ms, want int }{{2999, 2}, {3149, 2}, {3150, 1}, {8149, 1}, {8150, 0}}
	for _, step := range steps {
		active := ts.Advance(at(step.ms))
		if ts.Len() != step.want || active != (step.want > 0) || ts.Empty() != (step.want == 0) {
			t.Fatalf("at %dms: %d toasts, active=%v", step.ms, ts.Len(), active)
		}
	}
}

func TestToastsDedupeRefreshesTimerAndCapDropsOldestCalmToast(t *testing.T) {
	ts := NewToasts()
	ts.Push(plugin.ToastInfo, "saved", at(0))
	ts.Push(plugin.ToastInfo, "saved", at(1000))
	ts.Push(plugin.ToastError, "saved", at(1000))
	if ts.Len() != 2 {
		t.Fatalf("same text with another level should stack: %d", ts.Len())
	}
	ts.Advance(at(2900))
	if ts.Len() != 2 {
		t.Fatal("refreshed toast expired on its original deadline")
	}
	ts.Advance(at(3150))
	if ts.Len() != 1 {
		t.Fatalf("refreshed toast should be gone, %d left", ts.Len())
	}
	for i := range 6 {
		ts.Push(plugin.ToastInfo, fmt.Sprint("n", i), at(6000))
	}
	f := newFrame(40, 20)
	ts.Draw(f.Canvas(), at(7000), false, draw.Rect{})
	text := f.PlainText()
	if ts.Len() != 2 || strings.Contains(text, "n4") || !strings.Contains(text, "saved") || !strings.Contains(text, "n5") {
		t.Fatalf("cap: %d toasts\n%s", ts.Len(), text)
	}
}

func TestToastsAnimateOnlyWhileSliding(t *testing.T) {
	ts := NewToasts()
	ts.Push(plugin.ToastInfo, "hello", at(0))
	for _, step := range []struct {
		ms   int
		want bool
	}{{0, true}, {149, true}, {150, false}, {1999, false}, {2000, true}, {2149, true}, {2150, false}} {
		if got := ts.Animating(at(step.ms)); got != step.want {
			t.Errorf("Animating at %dms = %v", step.ms, got)
		}
	}
}

func TestToastsDrawBottomRightSlideInAndDismissOnClick(t *testing.T) {
	ts := NewToasts()
	ts.Push(plugin.ToastSuccess, "Saved 日本語", at(0))
	f := newFrame(30, 5)
	ts.Draw(f.Canvas(), at(0), false, draw.Rect{})
	if strings.TrimSpace(f.PlainText()) != "" {
		t.Fatalf("toast should start off-screen:\n%s", f.PlainText())
	}
	f = newFrame(30, 5)
	ts.Draw(f.Canvas(), at(0), true, draw.Rect{})
	settled := f.PlainText()
	if settled != "\n\n\n              + Saved 日本語\n" {
		t.Fatalf("reduced motion render:\n%q", settled)
	}
	f = newFrame(30, 5)
	ts.Draw(f.Canvas(), at(60), false, draw.Rect{})
	if x, _ := rowOf(t, f, "+"); x <= 14 {
		t.Fatalf("mid-slide toast should still be right of its resting place, x=%d", x)
	}
	f = newFrame(30, 5)
	ts.Draw(f.Canvas(), at(1000), false, draw.Rect{})
	if f.PlainText() != settled {
		t.Fatalf("settled render:\n%q", f.PlainText())
	}
	if f.CellAt(13, 3).Style == f.CellAt(12, 3).Style || f.CellAt(28, 3).Style != f.CellAt(13, 3).Style || f.CellAt(29, 3).Style != f.CellAt(12, 3).Style {
		t.Fatal("toast box should span one padding cell each side and leave a one-cell margin")
	}
	press(zonesOf(f), 20, 3, 1)
	if !ts.Animating(at(1001)) || ts.Advance(at(1150)) {
		t.Fatal("click should dismiss the toast with a slide-out")
	}
}

func TestToastsWrapLongTextToFourLines(t *testing.T) {
	ts := NewToasts()
	ts.Push(plugin.ToastError, strings.Repeat("lorem ipsum ", 40), at(0))
	f := newFrame(80, 10)
	ts.Draw(f.Canvas(), at(500), false, draw.Rect{})
	var lines []string
	for _, line := range strings.Split(f.PlainText(), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) != 4 || !strings.HasSuffix(lines[3], "~") {
		t.Fatalf("lines: %q", lines)
	}
	for _, line := range lines {
		if width := draw.TextWidth(strings.TrimLeft(line, " ")); width > 48 {
			t.Fatalf("toast line too wide (%d): %q", width, line)
		}
	}
}
