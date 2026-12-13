package e2e

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	chromeDark  = "rainbow-dark"
	chromeLight = "paper"
	checkGlyph  = "✓"
)

func chromeColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func chromeFg(id string, role theme.Role) rig.Color {
	return chromeColor(theme.NewRegistry().GetOrDefault(id).Style(role).FG)
}

func chromeBg(id string, role theme.Role) rig.Color {
	return chromeColor(theme.NewRegistry().GetOrDefault(id).Style(role).BG)
}

func chromeRowHas(tm *rig.Term, row int, text string) *rig.Screen {
	return tm.WaitForFunc("row has "+text, func(s *rig.Screen) bool { return strings.Contains(s.Line(row), text) })
}

func chromeRowLacks(tm *rig.Term, row int, text string) *rig.Screen {
	return tm.WaitForFunc("row lacks "+text, func(s *rig.Screen) bool { return !strings.Contains(s.Line(row), text) })
}

func chromeStatusHas(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("status bar has "+text, func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), text)
	})
}

func chromeStatusSettled(tm *rig.Term, text string) *rig.Screen {
	chromeStatusHas(tm, text)
	return tm.WaitStable(250 * time.Millisecond)
}

func chromeStatusLacks(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("status bar lacks "+text, func(s *rig.Screen) bool {
		_, rows := s.Size()
		return !strings.Contains(s.Line(rows-1), text)
	})
}

func chromeFindOnRow(t testing.TB, s *rig.Screen, row int, text string) int {
	t.Helper()
	for _, p := range s.FindAll(text) {
		if p.Y == row {
			return p.X
		}
	}
	t.Fatalf("%q is not on row %d: %q", text, row, s.Line(row))
	return -1
}

func chromeHome(t testing.TB, topLevel string) string {
	t.Helper()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "mdo", "config.toml"), topLevel+"[ui]\nreduced_motion = true\n")
	return home
}

func chromeConfig(t testing.TB, tm *rig.Term) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tm.ConfigDir(), "config.toml"))
	if err != nil {
		return ""
	}
	return string(data)
}

func chromeWaitConfigFunc(t testing.TB, tm *rig.Term, desc string, ok func(config string) bool) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		config := chromeConfig(t, tm)
		if ok(config) {
			return config
		}
		if time.Now().After(deadline) {
			t.Fatalf("config.toml never satisfied %q:\n%s", desc, config)
		}
		tm.WaitStable(20*time.Millisecond, 200*time.Millisecond)
	}
}

func chromeWaitConfig(t testing.TB, tm *rig.Term, want string) string {
	t.Helper()
	return chromeWaitConfigFunc(t, tm, "contains "+want, func(config string) bool { return strings.Contains(config, want) })
}

func menuHighlights(s *rig.Screen, item string) int {
	selected := chromeBg(chromeDark, theme.MenuItemSelected)
	count := 0
	for _, p := range s.FindAll(item) {
		end := p.X + len([]rune(item))
		whole := s.Cell(end, p.Y).Content == " " && strings.Contains(" │", s.Cell(end+1, p.Y).Content)
		if p.Y > 0 && whole && s.Cell(p.X, p.Y).Bg == selected && s.Cell(p.X-1, p.Y).Bg == selected {
			count++
		}
	}
	return count
}

func menuSelected(tm *rig.Term, item string) *rig.Screen {
	return tm.WaitForFunc("menu item "+item+" is highlighted", func(s *rig.Screen) bool { return menuHighlights(s, item) == 1 })
}

func menuNotSelected(tm *rig.Term, item string) *rig.Screen {
	return tm.WaitForFunc("menu item "+item+" is shown without highlight", func(s *rig.Screen) bool {
		return s.Contains(item) && menuHighlights(s, item) == 0
	})
}

func menuTitleOpen(t testing.TB, tm *rig.Term, title string) *rig.Screen {
	t.Helper()
	selected := chromeBg(chromeDark, theme.MenuItemSelected)
	return tm.WaitForFunc("menu title "+title+" is open", func(s *rig.Screen) bool {
		for _, p := range s.FindAll(title) {
			if p.Y == 0 {
				return s.Cell(p.X, 0).Bg == selected
			}
		}
		return false
	})
}

func menuClosed(tm *rig.Term) *rig.Screen {
	bar := chromeBg(chromeDark, theme.StatusBar)
	return tm.WaitForFunc("no menu is open", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		for x := 0; x < cols; x++ {
			if s.Cell(x, 0).Bg != bar {
				return false
			}
		}
		return !strings.Contains(s.Line(1), "╭")
	})
}

func menuBox(t testing.TB, s *rig.Screen) (left, top, right, bottom int) {
	t.Helper()
	corners := s.FindAll("╭")
	if len(corners) == 0 {
		t.Fatalf("no menu box on screen:\n%s", s.Text())
	}
	left, top = corners[0].X, corners[0].Y
	cols, rows := s.Size()
	for right = left + 1; right < cols && s.Cell(right, top).Content != "╮"; right++ {
	}
	for bottom = top + 1; bottom < rows && s.Cell(left, bottom).Content != "╰"; bottom++ {
	}
	if right >= cols || bottom >= rows {
		t.Fatalf("menu box at (%d,%d) is not closed on screen:\n%s", left, top, s.Text())
	}
	return left, top, right, bottom
}

func trimBlankRows(rows []string) []string {
	for len(rows) > 0 && strings.TrimSpace(rows[0]) == "" {
		rows = rows[1:]
	}
	for len(rows) > 0 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

func menuRows(t testing.TB, s *rig.Screen) []string {
	t.Helper()
	left, top, right, bottom := menuBox(t, s)
	var rows []string
	for y := top + 1; y < bottom; y++ {
		var b strings.Builder
		for x := left + 1; x < right; x++ {
			if c := s.Cell(x, y); c.Width > 0 {
				b.WriteString(c.Content)
			}
		}
		rows = append(rows, b.String())
	}
	return trimBlankRows(rows)
}

type menuRect struct{ left, top, right, bottom int }

func menuBoxes(s *rig.Screen) []menuRect {
	cols, rows := s.Size()
	var boxes []menuRect
	for _, corner := range s.FindAll("╭") {
		box := menuRect{left: corner.X, top: corner.Y}
		for box.right = box.left + 1; box.right < cols && s.Cell(box.right, box.top).Content != "╮"; box.right++ {
		}
		for box.bottom = box.top + 1; box.bottom < rows && s.Cell(box.left, box.bottom).Content != "╰"; box.bottom++ {
		}
		if box.right < cols && box.bottom < rows {
			boxes = append(boxes, box)
		}
	}
	return boxes
}

func menuRectRows(s *rig.Screen, box menuRect) []string {
	var rows []string
	for y := box.top + 1; y < box.bottom; y++ {
		var b strings.Builder
		for x := box.left + 1; x < box.right; x++ {
			if c := s.Cell(x, y); c.Width > 0 {
				b.WriteString(c.Content)
			}
		}
		rows = append(rows, b.String())
	}
	return trimBlankRows(rows)
}

type menuRow struct {
	title     string
	shortcut  string
	submenu   bool
	separator bool
}

func menuParseRow(row string) menuRow {
	if strings.Contains(row, "───") {
		return menuRow{separator: true}
	}
	body := strings.TrimSpace(row)
	parsed := menuRow{submenu: strings.HasSuffix(body, "›")}
	body = strings.TrimSpace(strings.TrimSuffix(body, "›"))
	body = strings.TrimSpace(strings.TrimLeft(body, checkGlyph+"•"))
	if gap := strings.Index(body, "  "); gap >= 0 {
		parsed.shortcut = strings.TrimSpace(body[gap:])
		body = body[:gap]
	}
	parsed.title = body
	return parsed
}

func menuBarTitles(s *rig.Screen) []string {
	var titles []string
	for _, field := range strings.Fields(s.Line(0)) {
		if field != "MDO" && strings.Trim(field, "▌") != "" {
			titles = append(titles, field)
		}
	}
	return titles
}

func menuBarMnemonic(t testing.TB, s *rig.Screen, title string) string {
	t.Helper()
	x := chromeFindOnRow(t, s, 0, title)
	found := ""
	for i := range []rune(title) {
		if cell := s.Cell(x+i, 0); cell.Underlined() {
			if found != "" {
				t.Fatalf("%s underlines more than one letter", title)
			}
			found = strings.ToLower(cell.Content)
		}
	}
	return found
}

func menuOpenTitle(s *rig.Screen) string {
	selected := chromeBg(chromeDark, theme.MenuItemSelected)
	cols, _ := s.Size()
	var b strings.Builder
	for x := 0; x < cols; x++ {
		if s.Cell(x, 0).Bg == selected {
			b.WriteString(s.Cell(x, 0).Content)
		}
	}
	return strings.TrimSpace(b.String())
}

func menuHighlightedRows(s *rig.Screen) string {
	selected := chromeBg(chromeDark, theme.MenuItemSelected)
	cols, rows := s.Size()
	var marks []string
	for y := 1; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if s.Cell(x, y).Bg == selected {
				marks = append(marks, fmt.Sprintf("%d:%d:%s", x, y, s.Line(y)))
				break
			}
		}
	}
	return strings.Join(marks, " ")
}

func menuGoTo(t testing.TB, tm *rig.Term, item string) *rig.Screen {
	t.Helper()
	scr := tm.Screen()
	for range 80 {
		if menuHighlights(scr, item) == 1 {
			return scr
		}
		before := menuHighlightedRows(scr)
		tm.Press("down")
		scr = tm.WaitForFunc("the menu selection moves on towards "+item, func(s *rig.Screen) bool { return menuHighlightedRows(s) != before })
	}
	t.Fatalf("no menu item %q in the open menu:\n%s", item, scr.Text())
	return nil
}

func menuTopPad(s *rig.Screen, box menuRect) int {
	if box.top+1 >= box.bottom {
		return 0
	}
	for x := box.left + 1; x < box.right; x++ {
		if strings.TrimSpace(s.Cell(x, box.top+1).Content) != "" {
			return 0
		}
	}
	return 1
}

func menuBarGoTo(t testing.TB, tm *rig.Term, title string) *rig.Screen {
	t.Helper()
	scr := tm.Screen()
	for range 20 {
		open := menuOpenTitle(scr)
		if open == title {
			return scr
		}
		tm.Press("tab")
		scr = tm.WaitForFunc("the menu after "+open+" opens", func(s *rig.Screen) bool {
			next := menuOpenTitle(s)
			return next != "" && next != open
		})
	}
	t.Fatalf("the menu bar never reached %s:\n%s", title, scr.Text())
	return nil
}

type menuWalker struct {
	t        testing.TB
	tm       *rig.Term
	disabled rig.Color
	listing  map[string][]menuRow
	order    []string
}

func (w *menuWalker) collect(path string, known []menuRect) {
	w.t.Helper()
	scr := w.tm.WaitForFunc(fmt.Sprintf("%d open menu levels at %s", len(known)+1, path), func(s *rig.Screen) bool {
		return len(menuBoxes(s)) == len(known)+1
	})
	var box menuRect
	for _, candidate := range menuBoxes(scr) {
		if !slices.Contains(known, candidate) {
			box = candidate
		}
	}
	var rows []menuRow
	for _, row := range menuRectRows(scr, box) {
		rows = append(rows, menuParseRow(row))
	}
	w.listing[path] = rows
	w.order = append(w.order, path)
	position := 0
	topPad := menuTopPad(scr, box)
	for y, row := range rows {
		if row.separator {
			continue
		}
		rowY := box.top + 1 + topPad + y
		x, _, _ := scr.Region(box.left, rowY, box.right-box.left, 1).Find(row.title)
		if scr.Cell(box.left+x, rowY).Fg == w.disabled {
			continue
		}
		if row.submenu {
			w.tm.Press("home")
			for range position {
				w.tm.Press("down")
			}
			w.tm.Press("right")
			w.collect(path+" ▸ "+row.title, append(slices.Clone(known), box))
			w.tm.Press("left")
			w.tm.WaitForFunc("the submenu of "+row.title+" closes", func(s *rig.Screen) bool { return len(menuBoxes(s)) == len(known)+1 })
		}
		position++
	}
}

func menuWalkAll(t testing.TB, tm *rig.Term) *menuWalker {
	t.Helper()
	w := &menuWalker{t: t, tm: tm, disabled: chromeFg(chromeDark, theme.MenuItemDisabled), listing: map[string][]menuRow{}}
	scr := tm.Screen()
	for _, title := range menuBarTitles(scr) {
		tm.Click(chromeFindOnRow(t, scr, 0, title), 0)
		menuTitleOpen(t, tm, title)
		w.collect(title, nil)
		tm.Press("esc")
		menuClosed(tm)
	}
	return w
}

func (w *menuWalker) shortcut(path, item string) string {
	for _, row := range w.listing[path] {
		if row.title == item {
			return row.shortcut
		}
	}
	return "no such item"
}

func (w *menuWalker) describe() string {
	var b strings.Builder
	for _, path := range w.order {
		b.WriteString(path + "\n")
		for _, row := range w.listing[path] {
			switch {
			case row.separator:
				b.WriteString("    ────\n")
			case row.submenu:
				b.WriteString("    " + row.title + " ›\n")
			default:
				b.WriteString(fmt.Sprintf("    %-40s %s\n", row.title, row.shortcut))
			}
		}
	}
	return b.String()
}

func TestMenuKeyboardNavigatesMenusAndItems(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("f10")
	menuTitleOpen(t, tm, "File")
	menuSelected(tm, "New")
	tm.SnapshotPNG("file-menu")
	tm.Press("right")
	menuSelected(tm, "Note")
	tm.Press("right")
	menuTitleOpen(t, tm, "Edit")
	menuSelected(tm, "Cut")
	menuNotSelected(tm, "Undo")
	tm.Press("up")
	menuSelected(tm, "Change Indentation…")
	tm.Press("down")
	menuSelected(tm, "Cut")
	tm.Press("left")
	menuTitleOpen(t, tm, "File")
	tm.Press("left")
	menuTitleOpen(t, tm, "Help")
	tm.Press("right")
	menuTitleOpen(t, tm, "File")
	tm.Press("up")
	menuSelected(tm, "Quit")
	tm.Press("down")
	menuSelected(tm, "New")
	tm.Press("down", "down", "down", "down")
	rows := menuRows(t, menuSelected(tm, "Open Recent"))
	if len(rows) < 13 || menuParseRow(rows[5]).title != "Daily Notes" || !menuParseRow(rows[6]).separator || menuParseRow(rows[7]).separator {
		t.Fatalf("the File menu must separate its first group from the next: %q", rows)
	}
	tm.Press("down", "down")
	menuSelected(tm, menuParseRow(rows[7]).title)
	tm.Press("up", "up")
	menuSelected(tm, "Open Recent")
	tm.Press("end")
	menuSelected(tm, "Quit")
	tm.Press("home")
	menuSelected(tm, "New")
	tm.Press("esc")
	menuClosed(tm)
	tm.Type("typed after menu")
	tm.ExpectText("typed after menu")
}

func TestMenuEnterRunsTheSelectedCommand(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("f10")
	menuSelected(tm, "New")
	tm.Press("enter")
	menuSelected(tm, "Note")
	tm.Press("enter")
	menuClosed(tm)
	chromeRowHas(tm, 1, "Untitled-1")
	chromeStatusHas(tm, "Untitled-1")
	tm.Type("into the new file")
	tm.ExpectText("into the new file")
}

func TestMenuMnemonicsOpenMenusAndActivateItems(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	scr := tm.WaitFor("Markdown Office sample vault")
	for _, title := range []string{"File", "Edit", "View", "Insert", "Tools", "Help"} {
		if letter := menuBarMnemonic(t, scr, title); letter != strings.ToLower(title[:1]) {
			t.Fatalf("the first letter of %s must be its underlined mnemonic, got %q", title, letter)
		}
	}
	if letter := menuBarMnemonic(t, scr, "Format"); letter != "o" {
		t.Fatalf("File owns f, so Format must underline its next free letter o, got %q", letter)
	}
	tm.Press("alt+o")
	menuTitleOpen(t, tm, "Format")
	tm.ExpectText("Strikethrough")
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("alt+v")
	menuTitleOpen(t, tm, "View")
	tm.ExpectText("Word Wrap")
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("alt+f")
	menuTitleOpen(t, tm, "File")
	tm.Type("s")
	menuSelected(tm, "Save")
	tm.Type("s")
	menuSelected(tm, "Save As…")
	tm.Type("s")
	menuSelected(tm, "Save All")
	tm.Type("s")
	menuSelected(tm, "Save as Template…")
	tm.Type("s")
	menuSelected(tm, "Save")
	menuTitleOpen(t, tm, "File")
	tm.Type("n")
	menuSelected(tm, "Note")
	tm.Press("left")
	menuSelected(tm, "New")
	tm.Type("c")
	menuSelected(tm, "Close Tab")
	menuTitleOpen(t, tm, "File")
	tm.Press("enter")
	menuClosed(tm)
	chromeRowLacks(tm, 1, "README.md")
}

func TestMenuSubmenusOpenAndClose(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Click(chromeFindOnRow(t, tm.Screen(), 0, "Preferences"), 0)
	menuTitleOpen(t, tm, "Preferences")
	menuGoTo(t, tm, "Theme")
	tm.ExpectNoText("Color Theme…")
	tm.Press("right")
	menuSelected(tm, "Color Theme…")
	tm.ExpectText("Next Theme")
	tm.SnapshotPNG("preferences-submenu")
	tm.Press("left")
	tm.ExpectNoText("Color Theme…")
	menuSelected(tm, "Theme")
	menuTitleOpen(t, tm, "Preferences")
	tm.Press("enter")
	menuSelected(tm, "Color Theme…")
	tm.Press("esc")
	tm.ExpectNoText("Color Theme…")
	menuTitleOpen(t, tm, "Preferences")
	tm.Press("right")
	menuSelected(tm, "Color Theme…")
	tm.Press("down")
	menuSelected(tm, "Next Theme")
	tm.Press("up", "enter")
	tm.ExpectText("Pick a theme")
	tm.ExpectNoText("Next Theme")
	tm.Press("esc")
	tm.ExpectNoText("Pick a theme")

	tm.Press("alt+f")
	menuTitleOpen(t, tm, "File")
	tm.Press("down", "down", "down", "down")
	menuSelected(tm, "Open Recent")
	tm.Press("right")
	scr := menuSelected(tm, "README.md")
	if boxes := len(scr.FindAll("╭")); boxes != 2 {
		t.Fatalf("the submenu is a second box, found %d boxes", boxes)
	}
	tm.Press("left")
	tm.WaitForFunc("recent submenu closed", func(s *rig.Screen) bool { return len(s.FindAll("╭")) == 1 })
	tm.Press("left")
	menuTitleOpen(t, tm, "Help")
}

func TestMenuDisabledItemsAreDimmedAndInert(t *testing.T) {
	t.Parallel()
	disabled := chromeFg(chromeDark, theme.MenuItemDisabled)
	enabled := chromeFg(chromeDark, theme.MenuItem)
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	tm.ExpectStyleAt("Undo", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.ExpectStyleAt("Redo", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.ExpectStyleAt("Paste", func(c rig.Cell) bool { return c.Fg == enabled })
	menuSelected(tm, "Cut")
	menuNotSelected(tm, "Undo")
	tm.Press("home")
	menuSelected(tm, "Cut")
	tm.Type("u")
	menuSelected(tm, "Cut")
	menuNotSelected(tm, "Redo")
	undoX, undoY, _ := tm.Screen().Find("Undo")
	tm.Click(undoX, undoY)
	menuNotSelected(tm, "Undo")
	menuTitleOpen(t, tm, "Edit")
	tm.Press("esc")
	menuClosed(tm)
	tm.Type("x")
	chromeStatusHas(tm, "README.md ●")
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	tm.ExpectStyleAt("Undo", func(c rig.Cell) bool { return c.Fg != disabled })
	menuSelected(tm, "Undo")
	tm.Press("enter")
	menuClosed(tm)
	chromeStatusLacks(tm, "●")

	welcome := start(t, launch{})
	welcome.WaitFor("Start")
	welcome.Press("alt+f")
	menuTitleOpen(t, welcome, "File")
	welcome.ExpectStyleAt("Save As…", func(c rig.Cell) bool { return c.Fg == disabled })
	welcome.ExpectStyleAt("Save", func(c rig.Cell) bool { return c.Fg == disabled })
	welcome.ExpectStyleAt("Quit", func(c rig.Cell) bool { return c.Fg == enabled })
	menuGoTo(t, welcome, "Quit")
	welcome.Press("down")
	menuSelected(welcome, "New")
	menuNotSelected(welcome, "Save As…")
	welcome.Type("s")
	menuNotSelected(welcome, "Save As…")
	welcome.ExpectNoText("Saved")
}

func menuItemChecked(t testing.TB, tm *rig.Term, item string, want bool) {
	t.Helper()
	tm.WaitForFunc(item+" checked state", func(s *rig.Screen) bool {
		x, y, ok := s.Find(item)
		if !ok {
			return false
		}
		return (s.Cell(x-2, y).Content == checkGlyph) == want
	})
}

func TestMenuCheckableItemsToggle(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, cols: 60, rows: 20, config: "[sidebar]\nvisible = true\n"})
	tm.WaitFor("# Long file")
	tm.Resize(100, 30)
	tm.WaitFor("Roadmap.md")
	tm.Press("alt+v")
	menuTitleOpen(t, tm, "View")
	menuItemChecked(t, tm, "Word Wrap", true)
	menuItemChecked(t, tm, "Sidebar", true)
	menuItemChecked(t, tm, "Show Whitespace", false)
	menuItemChecked(t, tm, "Zen Mode", false)
	tm.Type("w")
	menuSelected(tm, "Word Wrap")
	tm.Press("enter")
	menuClosed(tm)
	chromeWaitConfig(t, tm, "soft_wrap = false")
	tm.Press("alt+v")
	menuTitleOpen(t, tm, "View")
	menuItemChecked(t, tm, "Word Wrap", false)
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("alt+z")
	chromeWaitConfig(t, tm, "soft_wrap = true")
	tm.Press("alt+v")
	menuItemChecked(t, tm, "Word Wrap", true)
	tm.Press("down")
	menuSelected(tm, "Sidebar")
	tm.Press("enter")
	menuClosed(tm)
	tm.ExpectNoText("Roadmap.md")
	tm.Press("alt+v")
	menuItemChecked(t, tm, "Sidebar", false)
	tm.Press("down", "space")
	menuClosed(tm)
	tm.ExpectText("Roadmap.md")
}

func menuSubmenuShortcuts(t testing.TB, tm *rig.Term, parent string) map[string]string {
	t.Helper()
	menuSelected(tm, parent)
	tm.Press("right")
	s := tm.WaitForFunc("the "+parent+" submenu", func(s *rig.Screen) bool { return len(menuBoxes(s)) >= 2 })
	boxes := menuBoxes(s)
	found := map[string]string{}
	for _, row := range menuRectRows(s, boxes[len(boxes)-1]) {
		if r := menuParseRow(row); r.title != "" && !r.separator {
			found[r.title] = r.shortcut
		}
	}
	return found
}

func menuClickItem(t testing.TB, tm *rig.Term, item string) {
	t.Helper()
	s := tm.WaitForFunc("a menu showing "+item, func(s *rig.Screen) bool {
		for _, box := range menuBoxes(s) {
			for _, row := range menuRectRows(s, box) {
				if menuParseRow(row).title == item {
					return true
				}
			}
		}
		return false
	})
	boxes := menuBoxes(s)
	for i := len(boxes) - 1; i >= 0; i-- {
		topPad := menuTopPad(s, boxes[i])
		for y, row := range menuRectRows(s, boxes[i]) {
			if menuParseRow(row).title == item {
				tm.Click(boxes[i].left+2, boxes[i].top+1+topPad+y)
				return
			}
		}
	}
}

func menuShortcuts(t testing.TB, s *rig.Screen) map[string]string {
	t.Helper()
	left, top, right, bottom := menuBox(t, s)
	found := map[string]string{}
	edge := -1
	for y := top + 1; y < bottom; y++ {
		var b strings.Builder
		for x := left + 1; x < right; x++ {
			b.WriteString(s.Cell(x, y).Content)
		}
		line := b.String()
		if strings.Contains(line, "──") {
			continue
		}
		trimmed := strings.TrimRight(line, " ›")
		body := strings.TrimLeft(trimmed, " "+checkGlyph)
		gap := strings.LastIndex(body, "  ")
		if gap < 0 {
			continue
		}
		title := strings.TrimSpace(body[:gap])
		found[title] = strings.TrimSpace(body[gap:])
		end := len([]rune(trimmed))
		if edge >= 0 && end != edge {
			t.Fatalf("shortcut of %q ends at column %d, others at %d:\n%s", title, end, edge, s.Text())
		}
		edge = end
	}
	return found
}

func TestMenuShortcutsAreAlignedAndWorkInLegacyMode(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("# Long file")
	tm.Press("alt+f")
	file := menuShortcuts(t, menuTitleOpen(t, tm, "File"))
	want := map[string]string{
		"Open File…": "Ctrl+O", "Quick Open…": "Ctrl+P", "Save": "Ctrl+S",
		"Save As…": "F12", "Save All": "Ctrl+Alt+S", "Close Tab": "Ctrl+W", "Quit": "Ctrl+Q",
	}
	for title, key := range want {
		if file[title] != key {
			t.Fatalf("File ▸ %s shows %q, want %q (all: %v)", title, file[title], key, file)
		}
	}
	newMenu := menuSubmenuShortcuts(t, tm, "New")
	if newMenu["Note"] != "Ctrl+N" {
		t.Fatalf("File ▸ New ▸ Note shows %q, want Ctrl+N (all: %v)", newMenu["Note"], newMenu)
	}
	tm.Press("left", "down")
	menuSelected(tm, "Open File…")
	tm.Press("right", "right")
	view := menuShortcuts(t, menuTitleOpen(t, tm, "View"))
	for title, key := range map[string]string{"Command Palette…": "F1", "Sidebar": `Ctrl+\`, "Zen Mode": "F11", "Word Wrap": "Alt+Z"} {
		if view[title] != key {
			t.Fatalf("View ▸ %s shows %q, want %q (all: %v)", title, view[title], key, view)
		}
	}
	goMenu := menuShortcuts(t, menuBarGoTo(t, tm, "Go"))
	for title, key := range map[string]string{"Go to Line…": "Ctrl+G", "Next Tab": "Ctrl+PgDn", "Previous Tab": "Ctrl+PgUp"} {
		if goMenu[title] != key {
			t.Fatalf("Go ▸ %s shows %q, want %q (all: %v)", title, goMenu[title], key, goMenu)
		}
	}
	tm.Press("esc")
	menuClosed(tm)

	tm.Press(strings.ToLower(view["Command Palette…"]))
	tm.ExpectText("Type a command")
	tm.Press("esc")
	tm.ExpectNoText("Type a command")
	tm.Press(strings.ToLower(view["Zen Mode"]))
	tm.ExpectNoText("Format")
	tm.Press(strings.ToLower(view["Zen Mode"]))
	tm.ExpectText("Format")
	tm.Press(strings.ToLower(view["Sidebar"]))
	tm.ExpectNoText("Roadmap.md")
	tm.Press(strings.ToLower(newMenu["Note"]))
	chromeRowHas(tm, 1, "Untitled-1")
	tm.Press("ctrl+pgup")
	chromeStatusHas(tm, "Long.md")
	tm.Press(strings.ToLower(file["Save As…"]))
	tm.ExpectText("Save As")
	tm.Press("esc")
	tm.ExpectNoText("Save As")
	tm.Press(strings.ToLower(goMenu["Go to Line…"]))
	tm.ExpectText("Go to Line")
	tm.Press("esc")
	tm.Press(strings.ToLower(file["Quit"]))
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

func TestMenuShortcutsPreferEnhancedBindingsWithKitty(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, keyboard: rig.KeyboardKitty})
	tm.WaitFor("# Long file")
	tm.Press("alt+f")
	file := menuShortcuts(t, menuTitleOpen(t, tm, "File"))
	if file["Save As…"] != "Ctrl+Shift+S" {
		t.Fatalf("File ▸ Save As… shows %q with the Kitty keyboard", file["Save As…"])
	}
	tm.Press("down")
	menuSelected(tm, "Open File…")
	tm.Press("right", "right")
	view := menuShortcuts(t, menuTitleOpen(t, tm, "View"))
	if view["Command Palette…"] != "Ctrl+Shift+P" {
		t.Fatalf("View ▸ Command Palette… shows %q with the Kitty keyboard", view["Command Palette…"])
	}
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("ctrl+shift+p")
	tm.ExpectText("Type a command")
	tm.Press("esc")
	tm.ExpectNoText("Type a command")
	tm.Press("ctrl+shift+s")
	tm.ExpectText("Save As")
	tm.Press("esc")
	tm.ExpectNoText("Save As")
	tm.Press("f1")
	tm.ExpectText("Type a command")
}

func TestMenuMouseOpensSwitchesAndCloses(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	scr := tm.WaitFor("Markdown Office sample vault")
	fileX, editX, viewX := chromeFindOnRow(t, scr, 0, "File"), chromeFindOnRow(t, scr, 0, "Edit"), chromeFindOnRow(t, scr, 0, "View")
	tm.MouseMove(editX, 0)
	menuClosed(tm)
	tm.Click(fileX, 0)
	menuTitleOpen(t, tm, "File")
	tm.ExpectText("Open Recent")
	tm.Click(fileX+1, 0)
	menuClosed(tm)
	tm.Click(fileX, 0)
	menuTitleOpen(t, tm, "File")
	tm.MouseMove(editX+1, 0)
	menuTitleOpen(t, tm, "Edit")
	tm.ExpectText("Duplicate Line")
	tm.MouseMove(viewX, 0)
	menuTitleOpen(t, tm, "View")
	scr = tm.ExpectText("Word Wrap")
	x, y, _ := scr.Find("Line Numbers")
	tm.MouseMove(x+2, y)
	menuSelected(tm, "Line Numbers")
	menuNotSelected(tm, "Command Palette…")
	x, y, _ = scr.Find("Folding")
	tm.MouseMove(x+3, y)
	menuSelected(tm, "Folding")
	scr = tm.ExpectText("Fold All")
	menuNotSelected(tm, "Fold All")
	x, y, _ = scr.Find("Fold All")
	tm.MouseMove(x+1, y)
	menuSelected(tm, "Fold All")
	menuSelected(tm, "Folding")
	x, y, _ = scr.Find("Zen Mode")
	tm.MouseMove(x+1, y)
	menuSelected(tm, "Zen Mode")
	scr = tm.ExpectNoText("Fold All")
	right := 0
	for _, box := range menuBoxes(scr) {
		right = max(right, box.right)
	}
	if cols, _ := scr.Size(); right+4 >= cols {
		t.Fatalf("no room right of the open menus to click away:\n%s", scr.Text())
	}
	tm.Click(right+4, 10)
	menuClosed(tm)
	tm.ExpectText("Format")
}

func TestMenuMouseClickRunsItem(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	scr := tm.WaitFor("Markdown Office sample vault")
	tm.Click(chromeFindOnRow(t, scr, 0, "File"), 0)
	menuTitleOpen(t, tm, "File")
	menuClickItem(t, tm, "New")
	menuClickItem(t, tm, "Note")
	menuClosed(tm)
	chromeRowHas(tm, 1, "Untitled-1")
	scr = tm.Screen()
	tm.Click(chromeFindOnRow(t, scr, 0, "Preferences"), 0)
	menuTitleOpen(t, tm, "Preferences")
	tm.ClickText("Theme")
	tm.ExpectText("Next Theme")
	tm.ClickText("Next Theme")
	menuBarTheme := theme.NewRegistry().Next(chromeDark)
	chromeStatusHas(tm, menuBarTheme.Name)
	tm.ExpectNoText("Next Theme")
}

func TestMenuContextMenuOpensAtPointerAndStaysOnScreen(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.RightClick(60, 8)
	scr := tm.WaitFor("Select All")
	left, top, right, bottom := menuBox(t, scr)
	if left != 60 || top != 8 {
		t.Fatalf("context menu opens at the pointer (60,8), got (%d,%d)", left, top)
	}
	tm.SnapshotPNG("context-menu")
	rows := menuRows(t, scr)
	if len(rows) < 6 || !strings.Contains(rows[0], "Cut") || !strings.Contains(rows[3], "───") || !strings.Contains(rows[5], "Command Palette…") {
		t.Fatalf("context menu rows: %q", rows)
	}
	if len(rows) > 6 && !menuParseRow(rows[6]).separator {
		t.Fatalf("what plugins add to the context menu comes after a separator: %q", rows)
	}
	width, height := right-left+1, bottom-top+1
	tm.Press("esc")
	tm.ExpectNoText("Select All")

	tm.RightClick(118, 33)
	scr = tm.WaitFor("Select All")
	left, top, right, bottom = menuBox(t, scr)
	if right != 119 || bottom > 35 || right-left+1 != width || bottom-top+1 != height {
		t.Fatalf("context menu near the corner must stay whole on screen: box (%d,%d)-(%d,%d), size %dx%d", left, top, right, bottom, width, height)
	}
	x, y, _ := scr.Find("Select All")
	tm.MouseMove(x+1, y)
	menuSelected(tm, "Select All")
	tm.Click(x+1, y)
	tm.ExpectNoText("Command Palette…")
	chromeStatusHas(tm, "lines,")

	tm.RightClick(60, 8)
	tm.WaitFor("Select All")
	tm.Click(40, 20)
	tm.ExpectNoText("Select All")
	tm.RightClick(60, 8)
	tm.WaitFor("Select All")
	tm.Press("down", "down", "down", "down")
	menuSelected(tm, "Command Palette…")
	tm.Press("enter")
	tm.ExpectText("Type a command")
}

const menuSuiteNote = "# Suite\n\nSome words before the sheet.\n\n" +
	"| Item | Qty | Price |\n| ---- | --: | ----: |\n| Pen  |   2 |  1.50 |\n| Ink  |   1 |  4.00 |\n\n" +
	"A drawing follows.\n\n" +
	"```pixels\nsize: 8x6\npalette:\n  .: transparent\n  r: #E40303 red\n---\n........\n.rr.....\n.rr.....\n........\n........\n........\n```\n\nThe end.\n"

type menuContext struct {
	name  string
	enter func(tm *rig.Term)
}

func menuBarShows(tm *rig.Term, title string) *rig.Screen {
	return tm.WaitForFunc("the menu bar shows "+title, func(s *rig.Screen) bool { return slices.Contains(menuBarTitles(s), title) })
}

func menuBarLacks(tm *rig.Term, title string) *rig.Screen {
	return tm.WaitForFunc("the menu bar drops "+title, func(s *rig.Screen) bool { return !slices.Contains(menuBarTitles(s), title) })
}

var menuContexts = []menuContext{
	{"Write", func(tm *rig.Term) {}},
	{"Mathlines", func(tm *rig.Term) {
		tm.Press("alt+a")
		menuBarShows(tm, "Mathlines")
	}},
	{"Pixels", func(tm *rig.Term) {
		tm.Press("alt+u")
		menuBarShows(tm, "Pixels")
	}},
}

func menuSuite(t testing.TB, cols, rows int, config string) *rig.Term {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Suite.md"), menuSuiteNote)
	tm := start(t, launch{args: []string{"Suite.md"}, dir: dir, cols: cols, rows: rows, config: config})
	chromeStatusHas(tm, "Ln 1, Col 1")
	return tm
}

func menuLeaveView(tm *rig.Term, c menuContext) {
	if c.name == "Write" {
		return
	}
	tm.Press("ctrl+e")
	menuBarLacks(tm, c.name)
}

func TestMenuNoMenuListsTheSameItemTwice(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 150, 60, "")
	for _, c := range menuContexts {
		c.enter(tm)
		w := menuWalkAll(t, tm)
		t.Logf("menus in %s:\n%s", c.name, w.describe())
		if c.name != "Write" && w.listing[c.name] == nil {
			t.Fatalf("the %s view contributes no menu of its own: %v", c.name, w.order)
		}
		for _, path := range w.order {
			seen := map[string]bool{}
			rows := w.listing[path]
			for i, row := range rows {
				switch {
				case row.separator && (i == 0 || i == len(rows)-1 || rows[i-1].separator):
					t.Errorf("%s in %s has a stray separator on row %d", path, c.name, i)
				case row.separator:
				case row.title == "":
					t.Errorf("%s in %s has an untitled item on row %d", path, c.name, i)
				case seen[row.title]:
					t.Errorf("%s in %s lists %q twice", path, c.name, row.title)
				}
				seen[row.title] = true
			}
		}
		for _, title := range []string{"File", "Edit", "View", "Insert", "Format", "Tools", "Go", "Help"} {
			if w.listing[title] == nil {
				t.Errorf("the %s menu is missing in %s", title, c.name)
			}
		}
		for item, key := range map[string]string{"Undo": "Ctrl+Z", "Cut": "Ctrl+X", "Copy": "Ctrl+C", "Paste": "Ctrl+V"} {
			if got := w.shortcut("Edit", item); got != key {
				t.Errorf("Edit ▸ %s shows %q in %s, where that key does it: %q", item, got, c.name, key)
			}
		}
		if got := w.shortcut("Edit", "Select All"); got != "Ctrl+A" {
			t.Errorf("Edit ▸ Select All shows %q in %s, where Ctrl+A does it", got, c.name)
		}
		if got := w.shortcut("Mathlines ▸ Cells", "Undo"); c.name == "Mathlines" && got != "Ctrl+Z" {
			t.Errorf("Mathlines ▸ Cells ▸ Undo owns Ctrl+Z in the grid, the menu shows %q", got)
		}
		menuLeaveView(tm, c)
	}
}

func TestMenuEveryMenuOpensByItsMnemonic(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 150, 40, "")
	for _, c := range menuContexts {
		c.enter(tm)
		scr := tm.Screen()
		titles := menuBarTitles(scr)
		letters := map[string]string{}
		for _, title := range titles {
			letter := menuBarMnemonic(t, scr, title)
			if letter == "" {
				continue
			}
			if other, taken := letters[letter]; taken {
				t.Fatalf("%s and %s share the mnemonic %s in %s", other, title, letter, c.name)
			}
			letters[letter] = title
		}
		t.Logf("mnemonics in %s: %v", c.name, letters)
		for _, letter := range slices.Sorted(maps.Keys(letters)) {
			tm.Press("alt+" + letter)
			menuTitleOpen(t, tm, letters[letter])
			if open := menuOpenTitle(tm.Screen()); open != letters[letter] {
				t.Fatalf("alt+%s must open only %s in %s, the bar highlights %q", letter, letters[letter], c.name, open)
			}
			tm.Press("esc")
			menuClosed(tm)
		}
		for title, want := range map[string]string{"File": "f", "Edit": "e", "View": "v", "Insert": "i", "Format": "o", "Tools": "t", "Go": "g", "Help": "h"} {
			if letters[want] != title {
				t.Errorf("%s must keep its mnemonic %s in %s, got %v", title, want, c.name, letters)
			}
		}
		menuLeaveView(tm, c)
	}
	tm.Press("f10")
	menuTitleOpen(t, tm, "File")
	tm.Press("alt+t")
	menuTitleOpen(t, tm, "Tools")
	tm.Press("alt+h")
	menuTitleOpen(t, tm, "Help")
	tm.Press("esc")
	menuClosed(tm)
}

func TestMenuMnemonicsNeverAdvertiseALetterThatRunsACommand(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 150, 40, "")
	scr := tm.Screen()
	if letter := menuBarMnemonic(t, scr, "Go"); letter != "g" {
		t.Fatalf("no command claims alt+g, so Go keeps its first letter, got %q", letter)
	}
	tm.Press("alt+g")
	menuTitleOpen(t, tm, "Go")
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("alt+u")
	menuBarShows(tm, "Pixels")
	tm.Press("ctrl+e")
	menuBarLacks(tm, "Pixels")
	bound := start(t, launch{args: []string{"README.md"}, cols: 150, config: "[keybindings]\n\"view.zen\" = [\"alt+v\"]\n"})
	scr = bound.WaitFor("Markdown Office sample vault")
	if letter := menuBarMnemonic(t, scr, "View"); letter != "w" {
		t.Fatalf("with alt+v bound to a command View must fall back to its next free letter, got %q", letter)
	}
	if letter := menuBarMnemonic(t, scr, "Insert"); letter != "i" {
		t.Fatalf("Insert keeps its first letter, got %q", letter)
	}
	bound.Press("alt+w")
	menuTitleOpen(t, bound, "View")
	bound.Press("esc")
	menuClosed(bound)
	bound.Press("alt+v")
	bound.ExpectNoText("Selection")
}

func menuBoxWith(t testing.TB, s *rig.Screen, depth int, item string) menuRect {
	t.Helper()
	boxes := menuBoxes(s)
	if len(boxes) != depth {
		t.Fatalf("want %d menu boxes whole on screen, got %d:\n%s", depth, len(boxes), s.Text())
	}
	for _, at := range s.FindAll(item) {
		for _, box := range boxes {
			if at.X > box.left && at.X < box.right && at.Y > box.top && at.Y < box.bottom {
				return box
			}
		}
	}
	t.Fatalf("no menu box holds %q:\n%s", item, s.Text())
	return menuRect{}
}

func menuScrollMarks(s *rig.Screen, box menuRect) (up, down bool) {
	for x := box.left; x <= box.right; x++ {
		up = up || s.Cell(x, box.top).Content == "▲"
		down = down || s.Cell(x, box.bottom).Content == "▼"
	}
	return up, down
}

func menuScrolled(t testing.TB, tm *rig.Term, depth int, wantUp, wantDown bool, shows, hides string) *rig.Screen {
	t.Helper()
	return tm.WaitForFunc(fmt.Sprintf("menu level %d showing %q, not %q, scroll marks up=%v down=%v", depth, shows, hides, wantUp, wantDown), func(s *rig.Screen) bool {
		boxes := menuBoxes(s)
		if len(boxes) != depth || !s.Contains(shows) || s.Contains(hides) {
			return false
		}
		up, down := menuScrollMarks(s, menuBoxWith(t, s, depth, shows))
		return up == wantUp && down == wantDown
	})
}

func TestMenuLongMenusScrollInAShortTerminal(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 60, 16, "")
	tm.Press("down", "down", "down", "down", "down")
	chromeStatusHas(tm, "Ln 6")
	tm.Press("alt+o")
	menuTitleOpen(t, tm, "Format")
	scr := menuScrolled(t, tm, 1, false, true, "Bold", "Auto-Pair Brackets and Quotes")
	if box := menuBoxWith(t, scr, 1, "Bold"); box.top != 1 || box.bottom != 15 || box.right > 59 {
		t.Fatalf("a menu taller than the screen fills the rows below the bar and no more: %+v", box)
	}
	tm.Press("end")
	menuScrolled(t, tm, 1, true, false, "Auto-Pair Brackets and Quotes", "Bold")
	scr = menuSelected(tm, "Auto-Pair Brackets and Quotes")
	x, y, _ := scr.Find("Blockquote")
	tm.Wheel(x, y, -1)
	scr = menuScrolled(t, tm, 1, true, true, "Wikilink", "Auto-Pair Brackets and Quotes")
	x, y, _ = scr.Find("Wikilink")
	tm.Wheel(x, y, -4)
	menuScrolled(t, tm, 1, false, true, "Bold", "Auto-Pair Brackets and Quotes")
	tm.Wheel(x, y, 4)
	menuScrolled(t, tm, 1, true, false, "Auto-Pair Brackets and Quotes", "Bold")
	tm.Press("home")
	menuScrolled(t, tm, 1, false, true, "Bold", "Auto-Pair Brackets and Quotes")
	menuSelected(tm, "Bold")

	menuGoTo(t, tm, "Table")
	tm.Press("right")
	menuScrolled(t, tm, 2, false, true, "Format Table", "Sort Rows by Column (Descending)")
	menuSelected(tm, "Format Table")
	tm.Press("end")
	scr = menuScrolled(t, tm, 2, true, false, "Sort Rows by Column (Descending)", "Format Table")
	menuSelected(tm, "Sort Rows by Column (Descending)")
	for _, box := range menuBoxes(scr) {
		if box.top < 1 || box.bottom > 15 || box.left < 0 || box.right > 59 {
			t.Fatalf("every menu level stays on screen: %+v\n%s", box, scr.Text())
		}
	}
	tm.Press("left")
	menuScrolled(t, tm, 1, true, true, "Blockquote", "Sort Rows")
	menuSelected(tm, "Table")
	tm.Press("esc")
	menuClosed(tm)

	tm.Press("alt+f")
	menuTitleOpen(t, tm, "File")
	menuScrolled(t, tm, 1, false, true, "New", "Quit")
	tm.Press("end")
	menuScrolled(t, tm, 1, true, false, "Quit", "New")
	menuSelected(tm, "Quit")
	tm.Press("esc")
	menuClosed(tm)

	tm.Resize(40, 9)
	chromeStatusHas(tm, "Ln ")
	tm.RightClick(38, 7)
	scr = menuScrolled(t, tm, 1, false, true, "Cut", "Format")
	if box := menuBoxWith(t, scr, 1, "Cut"); box.top < 0 || box.bottom > 8 || box.right > 39 {
		t.Fatalf("a context menu taller than the screen stays on it: %+v\n%s", box, scr.Text())
	}
	x, y, _ = scr.Find("Paste")
	tm.Wheel(x, y, 3)
	menuScrolled(t, tm, 1, true, false, "Format", "Cut")
	tm.Press("home")
	menuScrolled(t, tm, 1, false, true, "Cut", "Format")
	tm.Press("esc")
	tm.ExpectNoText("Paste")
}

var menuFirstItems = map[string][]string{
	"Insert": {"Date"}, "Format": {"Bold"}, "Tools": {"Spelling"},
	"Go": {"Go to Line…"}, "Preferences": {"Preferences…"}, "Help": {"Welcome"},
	"Mathlines": {"Edit Cell"}, "Pixels": {"Undo", "Select All"},
}

func TestMenuOverflowKeepsHiddenMenusReachable(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cols, rows int
		context    menuContext
	}{{54, 20, menuContexts[0]}, {81, 24, menuContexts[1]}, {78, 24, menuContexts[2]}} {
		tm := menuSuite(t, tc.cols, tc.rows, "")
		tc.context.enter(tm)
		where := fmt.Sprintf("%s at %dx%d", tc.context.name, tc.cols, tc.rows)
		scr := tm.Screen()
		shown := menuBarTitles(scr)
		if shown[len(shown)-1] != "…" || strings.Contains(scr.Line(0), "MDO") {
			t.Fatalf("the bar of %s must end in the overflow mark: %q", where, scr.Line(0))
		}
		shown = shown[:len(shown)-1]
		every := []string{"File", "Edit", "View", "Insert", "Format", "Tools", "Go", "Preferences"}
		if tc.context.name != "Write" {
			every = append(every, tc.context.name)
		}
		every = append(every, "Help")
		if !slices.Equal(shown, every[:len(shown)]) || len(shown) == len(every) {
			t.Fatalf("the bar of %s shows the first menus that fit, got %v", where, shown)
		}
		hidden := every[len(shown):]

		tm.Click(chromeFindOnRow(t, scr, 0, "…"), 0)
		scr = menuTitleOpen(t, tm, "…")
		var listed []string
		for _, row := range menuRows(t, scr) {
			if parsed := menuParseRow(row); !parsed.submenu {
				t.Fatalf("every row of the overflow list of %s opens a menu: %q", where, row)
			} else {
				listed = append(listed, parsed.title)
			}
		}
		if !slices.Equal(listed, hidden) {
			t.Fatalf("the overflow list of %s must hold %v, got %v", where, hidden, listed)
		}
		for _, title := range hidden {
			tm.Press("right")
			tm.WaitForFunc("the first enabled item of "+title+" is highlighted", func(s *rig.Screen) bool {
				return slices.ContainsFunc(menuFirstItems[title], func(item string) bool { return menuHighlights(s, item) == 1 })
			})
			scr = menuTitleOpen(t, tm, "…")
			if len(menuBoxes(scr)) == 0 {
				t.Fatalf("right must open %s from the overflow list of %s:\n%s", title, where, scr.Text())
			}
		}
		tm.Press("right")
		menuTitleOpen(t, tm, "File")
		tm.Press("left")
		scr = menuTitleOpen(t, tm, "…")
		if len(menuBoxes(scr)) != 1 {
			t.Fatalf("left from File wraps to the bare overflow list of %s:\n%s", where, scr.Text())
		}
		tm.Press("left")
		menuTitleOpen(t, tm, shown[len(shown)-1])
		tm.Press("esc")
		menuClosed(tm)

		tm.Press("alt+h")
		menuTitleOpen(t, tm, "…")
		menuSelected(tm, "Welcome")
		tm.Type("a")
		menuSelected(tm, "About MDO")
		tm.Press("enter")
		tm.WaitFor("plain Markdown files")
		tm.Press("esc")
		tm.ExpectNoText("plain Markdown files")
		menuClosed(tm)

		tm.Press("alt+i")
		menuTitleOpen(t, tm, "Insert")
		tm.Resize(30, tc.rows)
		scr = menuTitleOpen(t, tm, "…")
		if !scr.Contains("Horizontal Rule") || slices.Contains(menuBarTitles(scr), "Insert") {
			t.Fatalf("a menu whose title no longer fits stays open under the overflow mark in %s:\n%s", where, scr.Text())
		}
		tm.Resize(tc.cols, tc.rows)
		menuTitleOpen(t, tm, "Insert")
		tm.Press("esc")
		menuClosed(tm)
	}
}

func TestMenuOverflowMarkFollowsTheIconSet(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 50, 20, "icons = \"ascii\"\n")
	scr := tm.Screen()
	if titles := menuBarTitles(scr); titles[len(titles)-1] != "~" || strings.Contains(scr.Line(0), "…") {
		t.Fatalf("the ASCII icon set marks the overflow with ~: %q", scr.Line(0))
	}
	tm.Click(chromeFindOnRow(t, scr, 0, "~"), 0)
	menuTitleOpen(t, tm, "~")
	tm.ClickText("Help")
	tm.WaitFor("About MDO")
	tm.Press("alt+h")
	tm.WaitFor("About MDO")
	menuTitleOpen(t, tm, "~")
}
