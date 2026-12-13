package widget

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	menuClosed   = -1
	menuOverflow = -2
	noMnemonic   = rune(0)
	menuTitleGap = 1
)

type titleSpan struct{ x, w int }

type MenuBar struct {
	OnRun           func(run func())
	MnemonicBlocked func(title string, letter rune) bool
	StableMnemonics []string
	Surface         *draw.Style

	titles    []string
	mnemonics []rune
	entries   func(title string) []MenuEntry
	open      int
	menu      *Menu
	spans     []titleSpan
	fit       int
	rowY      int
	density   Density
	nav       NavKeys
}

func NewMenuBar() *MenuBar {
	return &MenuBar{open: menuClosed, fit: math.MaxInt, density: DefaultDensity()}
}

func (b *MenuBar) SetDensity(d Density) {
	b.density = d
	if b.menu != nil {
		b.menu.SetDensity(d)
	}
}

func (b *MenuBar) SetNavKeys(nav NavKeys) {
	b.nav = nav
	if b.menu != nil {
		b.menu.SetNavKeys(nav)
	}
}

func titleLetters(title string) []rune {
	var letters []rune
	for _, r := range title {
		if unicode.IsLetter(r) {
			letters = append(letters, unicode.ToLower(r))
		}
	}
	return letters
}

func AssignMnemonics(titles, settledFirst []string, blocked func(title string, letter rune) bool) []rune {
	assigned := make([]rune, len(titles))
	taken := map[rune]bool{}
	claim := func(index int, candidates []rune) {
		for _, letter := range candidates {
			if taken[letter] || (blocked != nil && blocked(titles[index], letter)) {
				continue
			}
			assigned[index], taken[letter] = letter, true
			return
		}
	}
	settle := func(member func(title string) bool) {
		for i, title := range titles {
			if letters := titleLetters(title); member(title) && len(letters) > 0 {
				claim(i, letters[:1])
			}
		}
		for i, title := range titles {
			if member(title) && assigned[i] == noMnemonic {
				claim(i, titleLetters(title))
			}
		}
	}
	settle(func(title string) bool { return slices.Contains(settledFirst, title) })
	settle(func(title string) bool { return !slices.Contains(settledFirst, title) })
	return assigned
}

func (b *MenuBar) SetMenus(titles []string, entries func(title string) []MenuEntry) {
	changed := !slices.Equal(titles, b.titles)
	b.titles, b.entries = titles, entries
	b.mnemonics = AssignMnemonics(titles, b.StableMnemonics, b.MnemonicBlocked)
	if changed && (b.open == menuOverflow || b.open >= len(titles)) {
		b.Close()
	}
}

func (b *MenuBar) Titles() []string { return b.titles }

func (b *MenuBar) Mnemonic(index int) (rune, bool) {
	if index < 0 || index >= len(b.mnemonics) || b.mnemonics[index] == noMnemonic {
		return noMnemonic, false
	}
	return b.mnemonics[index], true
}

func (b *MenuBar) IsOpen() bool { return b.menu != nil }

func (b *MenuBar) OpenIndex() int {
	if !b.IsOpen() || b.open == menuOverflow {
		return menuClosed
	}
	return b.open
}

func (b *MenuBar) OverflowOpen() bool { return b.IsOpen() && b.open == menuOverflow }

func (b *MenuBar) OpenTitle() string {
	switch {
	case !b.IsOpen():
		return ""
	case b.open != menuOverflow:
		return b.titles[b.open]
	}
	if index, ok := b.overflowTitle(b.visible()); ok {
		return b.titles[index]
	}
	return ""
}

func (b *MenuBar) Menu() *Menu { return b.menu }

func (b *MenuBar) Close() { b.open, b.menu = menuClosed, nil }

func (b *MenuBar) visible() int { return min(b.fit, len(b.titles)) }

func (b *MenuBar) overflowing() bool { return b.visible() < len(b.titles) }

func (b *MenuBar) entriesOf(title string) []MenuEntry {
	if b.entries == nil {
		return nil
	}
	return b.entries(title)
}

func (b *MenuBar) Open(index int) {
	switch {
	case index < 0 || index >= len(b.titles):
	case index >= b.visible():
		b.openOverflow()
		root := b.menu.levels[0]
		root.selectRow(index - b.visible())
		b.menu.openSubmenu(true)
	default:
		b.open = index
		b.menu = NewMenu(b.entriesOf(b.titles[index]), b.finish)
		b.menu.SetDensity(b.density)
		b.menu.SetNavKeys(b.nav)
	}
}

func (b *MenuBar) openOverflow() {
	hidden := b.titles[b.visible():]
	if len(hidden) == 0 {
		return
	}
	entries := make([]MenuEntry, len(hidden))
	for i, title := range hidden {
		entries[i] = MenuEntry{Title: title, Enabled: true, Submenu: func() []MenuEntry { return b.entriesOf(title) }}
	}
	b.open = menuOverflow
	b.menu = NewMenu(entries, b.finish)
	b.menu.SetDensity(b.density)
	b.menu.SetNavKeys(b.nav)
}

func (b *MenuBar) overflowTitle(visible int) (int, bool) {
	if !b.OverflowOpen() {
		return 0, false
	}
	root := b.menu.levels[0]
	if b.menu.Depth() < 2 || !root.navigable(root.selected) {
		return 0, false
	}
	return visible + root.selected, true
}

func (b *MenuBar) finish(run func()) {
	b.Close()
	switch {
	case run == nil:
	case b.OnRun != nil:
		b.OnRun(run)
	default:
		run()
	}
}

func (b *MenuBar) mnemonicIndex(letter rune) int {
	letter = unicode.ToLower(letter)
	if letter == noMnemonic {
		return menuClosed
	}
	return slices.Index(b.mnemonics, letter)
}

func (b *MenuBar) MnemonicTitle(letter rune) (string, bool) {
	index := b.mnemonicIndex(letter)
	if index == menuClosed {
		return "", false
	}
	return b.titles[index], true
}

func (b *MenuBar) OpenByMnemonic(letter rune) bool {
	index := b.mnemonicIndex(letter)
	if index == menuClosed {
		return false
	}
	b.Open(index)
	return true
}

func (b *MenuBar) position() int {
	if b.open == menuOverflow {
		return b.visible()
	}
	return min(b.open, b.visible())
}

func (b *MenuBar) openPosition(position int) {
	if position == b.visible() {
		b.openOverflow()
		return
	}
	b.Open(position)
}

func (b *MenuBar) openRelative(step int) {
	if index, ok := b.overflowTitle(b.visible()); ok && step > 0 {
		b.Open((index + 1) % len(b.titles))
		return
	}
	stops := b.visible()
	if b.overflowing() {
		stops++
	}
	if stops > 0 {
		b.openPosition((b.position() + step + stops) % stops)
	}
}

func altLetter(e plugin.KeyEvent) (rune, bool) {
	name, found := strings.CutPrefix(e.Key, "alt+")
	r, size := utf8.DecodeRuneInString(name)
	if !found || size == 0 || size != len(name) || !unicode.IsLetter(r) {
		return 0, false
	}
	return unicode.ToLower(r), true
}

func (b *MenuBar) HandleKey(e plugin.KeyEvent) bool {
	if !b.IsOpen() {
		return false
	}
	if action := b.nav.Action(e.Key); action != NavNone {
		if !b.menu.HandleKey(e) {
			b.handleNavSwitch(action)
		}
		return true
	}
	if letter, ok := altLetter(e); ok {
		b.OpenByMnemonic(letter)
		return true
	}
	switch {
	case e.Key == "tab":
		b.openRelative(1)
	case e.Key == "shift+tab":
		b.openRelative(-1)
	case b.menu.HandleKey(e):
	case e.Key == "left":
		b.openRelative(-1)
	case e.Key == "right":
		b.openRelative(1)
	}
	return true
}

func (b *MenuBar) handleNavSwitch(action NavAction) {
	switch action {
	case NavLeft:
		b.openRelative(-1)
	case NavRight:
		b.openRelative(1)
	}
}

func (b *MenuBar) toggle(position int) {
	if b.IsOpen() && b.position() == position {
		b.Close()
		return
	}
	b.openPosition(position)
}

func (b *MenuBar) titleMouse(position int) draw.MouseHandler {
	return func(e draw.MouseEvent) {
		switch {
		case e.Action == draw.MousePress && e.Button == draw.ButtonLeft:
			b.toggle(position)
		case e.Action == draw.MouseHover && b.IsOpen() && b.position() != position:
			b.openPosition(position)
		}
	}
}

func (b *MenuBar) titleGap() int { return max(0, b.density.MenuTitleGap) }

func (b *MenuBar) TitlesWidth() int {
	total := 0
	gap := b.titleGap()
	for i, title := range b.titles {
		if i > 0 {
			total += gap
		}
		total += draw.TextWidth(title) + 2
	}
	return total
}

func (b *MenuBar) fittingTitles(available int, ellipsisW int) int {
	if b.TitlesWidth() <= available {
		return len(b.titles)
	}
	gap := b.titleGap()
	used, shown := ellipsisW+2, 0
	for _, title := range b.titles {
		need := draw.TextWidth(title) + 2 + gap
		if used+need > available {
			break
		}
		used += need
		shown++
	}
	return shown
}

func (b *MenuBar) refit(shown int) {
	previous := b.visible()
	b.fit = shown
	if b.open != menuOverflow || b.visible() == previous {
		return
	}
	root := b.menu.levels[0]
	index, deeper := previous+root.selected, b.menu.levels[1:]
	switch {
	case !root.navigable(root.selected) || index >= len(b.titles):
		b.reopenOverflow(noSelection, nil)
	case index < b.visible() && len(deeper) > 0:
		b.open, b.menu = index, &Menu{levels: slices.Clone(deeper), done: b.finish, density: b.density}
	case index < b.visible():
		b.Open(index)
	default:
		b.reopenOverflow(index-b.visible(), deeper)
	}
}

func (b *MenuBar) reopenOverflow(selected int, deeper []*menuLevel) {
	if !b.overflowing() {
		b.Open(len(b.titles) - 1)
		return
	}
	b.openOverflow()
	if selected != noSelection {
		b.menu.levels[0].selectRow(selected)
		b.menu.levels = append(b.menu.levels, deeper...)
	}
}

func (b *MenuBar) DrawTitles(c draw.Canvas, x int) (endX int) {
	origin := c.ScreenRect()
	b.rowY = origin.Y
	b.spans = b.spans[:0]
	ellipsis := c.Icon(icons.Ellipsis)
	shown := b.fittingTitles(c.Width()-x, draw.TextWidth(ellipsis))
	b.refit(shown)
	gap := b.titleGap()
	for i, title := range b.titles[:shown] {
		if i > 0 {
			x += gap
		}
		w := draw.TextWidth(title) + 2
		b.spans = append(b.spans, titleSpan{x: origin.X + x, w: w})
		b.drawTitle(c, x, i, title)
		c.OnMouse(draw.Rect{X: x, W: w, H: 1}, b.titleMouse(i))
		x += w
	}
	if shown < len(b.titles) {
		if shown > 0 {
			x += gap
		}
		if w := draw.TextWidth(ellipsis) + 2; x+w <= c.Width() {
			b.spans = append(b.spans, titleSpan{x: origin.X + x, w: w})
			st := b.titleStyle(c, b.open == menuOverflow || b.open >= shown)
			c.Fill(draw.Rect{X: x, W: w, H: 1}, st)
			c.Text(x+1, 0, ellipsis, st)
			c.OnMouse(draw.Rect{X: x, W: w, H: 1}, b.titleMouse(shown))
			x += w
		}
	}
	return x
}

func (b *MenuBar) titleStyle(c draw.Canvas, open bool) draw.Style {
	if open && b.IsOpen() {
		return c.Style(theme.MenuItemSelected)
	}
	if b.Surface != nil {
		return *b.Surface
	}
	return c.Style(theme.MenuBar)
}

func (b *MenuBar) drawTitle(c draw.Canvas, x, index int, title string) {
	st := b.titleStyle(c, b.open == index)
	c.Fill(draw.Rect{X: x, W: draw.TextWidth(title) + 2, H: 1}, st)
	c.Text(x+1, 0, title, st)
	letter, ok := b.Mnemonic(index)
	if !ok {
		return
	}
	underlined := st
	underlined.Underline = draw.UnderlineSingle
	offset := 0
	buffer.EachCluster(title, func(start, end, cw int) bool {
		r, _ := utf8.DecodeRuneInString(title[start:end])
		if unicode.ToLower(r) == letter {
			c.TextMax(x+1+offset, 0, cw, title[start:end], underlined)
			return false
		}
		offset += cw
		return true
	})
}

func (b *MenuBar) DrawDropdown(c draw.Canvas) {
	if !b.IsOpen() {
		return
	}
	origin := c.ScreenRect()
	x, y := 0, b.rowY+1-origin.Y
	if len(b.spans) > 0 {
		x = b.spans[min(b.position(), len(b.spans)-1)].x - origin.X
	}
	below := draw.Rect{Y: y, W: c.Width(), H: c.Height() - y}
	b.menu.DrawAt(c.Sub(below), x, 0)
}
