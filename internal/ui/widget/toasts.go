package widget

import (
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	toastCapacity  = 2
	toastMaxWidth  = 50
	toastMaxLines  = 4
	toastMinText   = 4
	toastSlideTime = 150 * time.Millisecond

	shortToastRunes     = 40
	actionToastLifetime = 10 * time.Second
	infoActionLifetime  = 5 * time.Second
	successLifetime     = 4 * time.Second
	bulkUndoLifetime    = 30 * time.Second
)

type toast struct {
	level   plugin.ToastLevel
	text    string
	born    time.Time
	expires time.Time
	action  string
	hint    string
	run     func()
	source  string
	place   any
	undoes  bool
	byClick bool
	raised  time.Time
	hidden  bool
}

func (t *toast) actionLine(arrow string, keyed bool) string {
	line := arrow + " " + t.action
	if keyed && t.hint != "" {
		line += "  " + t.hint
	}
	return line
}

func (t *toast) leaving(now time.Time) bool { return !now.Before(t.expires) }

func (t *toast) gone(now time.Time) bool { return !now.Before(t.expires.Add(toastSlideTime)) }

func (t *toast) animating(now time.Time) bool {
	return now.Sub(t.born) < toastSlideTime || t.leaving(now)
}

func (t *toast) hiddenFraction(now time.Time) float64 {
	if t.leaving(now) {
		progress := min(1, float64(now.Sub(t.expires))/float64(toastSlideTime))
		return progress * progress
	}
	remaining := 1 - clampUnit(float64(now.Sub(t.born))/float64(toastSlideTime))
	return remaining * remaining * remaining
}

func clampUnit(v float64) float64 { return min(1, max(0, v)) }

type Toasts struct {
	items []*toast
}

type ToastOrigin struct {
	Source string
	Place  any
}

type ToastSnapshot struct {
	Level plugin.ToastLevel
	Text  string
}

func NewToasts() *Toasts { return &Toasts{} }

func (t *Toasts) Active(now time.Time) []ToastSnapshot {
	if t == nil {
		return nil
	}
	var out []ToastSnapshot
	for _, item := range t.items {
		if item == nil || item.hidden || item.gone(now) {
			continue
		}
		out = append(out, ToastSnapshot{Level: item.level, Text: item.text})
	}
	return out
}

func toastLifetime(level plugin.ToastLevel, text string) time.Duration {
	switch level {
	case plugin.ToastWarn:
		return 5 * time.Second
	case plugin.ToastError:
		return 8 * time.Second
	}
	if len([]rune(text)) <= shortToastRunes {
		return 2 * time.Second
	}
	return 3 * time.Second
}

func (t *Toasts) Push(level plugin.ToastLevel, text string, now time.Time) {
	t.push(&toast{level: level, text: text}, now)
}

func (t *Toasts) PushAction(level plugin.ToastLevel, text, action, hint string, run func(), now time.Time) {
	t.push(&toast{level: level, text: text, action: action, hint: hint, run: run}, now)
}

func (t *Toasts) PushFrom(origin ToastOrigin, level plugin.ToastLevel, text string, now time.Time) {
	t.push(&toast{level: level, text: text, source: origin.Source, place: origin.Place}, now)
}

func (t *Toasts) PushActionFrom(origin ToastOrigin, level plugin.ToastLevel, text, action, hint string, run func(), now time.Time) {
	t.push(&toast{level: level, text: text, action: action, hint: hint, run: run, source: origin.Source, place: origin.Place}, now)
}

func (t *Toasts) PushUndoFrom(origin ToastOrigin, level plugin.ToastLevel, text, action, hint string, run func(), now time.Time) {
	t.push(&toast{level: level, text: text, action: action, hint: hint, run: run, source: origin.Source, place: origin.Place, undoes: true}, now)
}

func (t *Toasts) PushClickOnlyFrom(origin ToastOrigin, level plugin.ToastLevel, text, action string, run func(), now time.Time) {
	t.push(&toast{level: level, text: text, action: action, run: run, source: origin.Source, place: origin.Place, byClick: true}, now)
}

func (t *Toasts) keyTarget(now time.Time) *toast {
	var newest, undo *toast
	for _, item := range t.items {
		if item.run == nil || item.byClick || item.hidden || item.leaving(now) {
			continue
		}
		if newest == nil || !item.raised.Before(newest.raised) {
			newest = item
		}
		if item.undoes && (undo == nil || !item.raised.Before(undo.raised)) {
			undo = item
		}
	}
	if undo != nil {
		return undo
	}
	return newest
}

func (t *Toasts) HasAction(now time.Time) bool { return t.keyTarget(now) != nil }

func (t *Toasts) RunLatestAction(now time.Time) bool {
	item := t.keyTarget(now)
	if item == nil {
		return false
	}
	item.expires = now
	item.run()
	return true
}

func (t *Toasts) DismissAwayFrom(place any, now time.Time) {
	for _, item := range t.items {
		if item.place != nil && item.place != place && item.level == plugin.ToastInfo && item.run == nil && !item.leaving(now) {
			item.expires = now
		}
	}
}

func (t *Toasts) Dismiss(place any, now time.Time) {
	for _, item := range t.items {
		if item.place == place && !item.leaving(now) {
			item.expires = now
		}
	}
}

func (t *Toasts) DismissHintsFrom(source string, now time.Time) {
	for _, item := range t.items {
		if item.source == source && item.level == plugin.ToastInfo && item.run == nil && !item.leaving(now) {
			item.expires = now
		}
	}
}

func (t *Toasts) DismissProblemsFrom(source string, now time.Time) {
	for _, item := range t.items {
		if item.source == source && (item.level == plugin.ToastError || item.level == plugin.ToastWarn) && !item.leaving(now) {
			item.expires = now
		}
	}
}

func (t *Toasts) push(next *toast, now time.Time) {
	lifetime := toastLifetime(next.level, next.text)
	switch {
	case next.run == nil:
	case next.undoes:
		lifetime = max(lifetime, bulkUndoLifetime)
	case next.level == plugin.ToastSuccess:
		lifetime = max(lifetime, successLifetime)
	case next.level == plugin.ToastInfo:
		lifetime = max(lifetime, infoActionLifetime)
	default:
		lifetime = max(lifetime, actionToastLifetime)
	}
	expires := now.Add(lifetime)
	for _, item := range t.items {
		if item.level == next.level && item.text == next.text && item.action == next.action && !item.leaving(now) {
			item.expires, item.run, item.hint = expires, next.run, next.hint
			item.raised, item.byClick = now, item.byClick || next.byClick
			return
		}
	}
	if next.source != "" && (next.level == plugin.ToastInfo || next.level == plugin.ToastSuccess) {
		t.items = slices.DeleteFunc(t.items, func(item *toast) bool {
			return item.source == next.source && item.level == next.level && !item.undoes && !item.leaving(now)
		})
	}
	next.born, next.expires, next.raised = now, expires, now
	t.items = append(t.items, next)
	t.items = slices.DeleteFunc(t.items, func(item *toast) bool { return item.gone(now) })
	for len(t.items) > toastCapacity {
		i := slices.IndexFunc(t.items, func(item *toast) bool { return item.leaving(now) })
		if i < 0 {
			i = slices.IndexFunc(t.items, func(item *toast) bool { return item != next && next.mayEvict(item) })
		}
		if i < 0 {
			break
		}
		t.items = slices.Delete(t.items, i, i+1)
	}
}

func (t *toast) alarming() bool {
	return t.level == plugin.ToastWarn || t.level == plugin.ToastError || t.undoes
}

func (t *toast) mayEvict(older *toast) bool {
	return !older.alarming() && (older.run == nil || t.run != nil)
}

func (t *Toasts) Advance(now time.Time) (active bool) {
	kept := t.items[:0]
	for _, item := range t.items {
		if !item.gone(now) {
			kept = append(kept, item)
		}
	}
	clear(t.items[len(kept):])
	t.items = kept
	return len(t.items) > 0
}

func (t *Toasts) Animating(now time.Time) bool {
	for _, item := range t.items {
		if item.animating(now) && !item.gone(now) {
			return true
		}
	}
	return false
}

func (t *Toasts) Empty() bool { return len(t.items) == 0 }

func (t *Toasts) Len() int { return len(t.items) }

func toastRole(level plugin.ToastLevel) theme.Role {
	switch level {
	case plugin.ToastSuccess:
		return theme.ToastSuccess
	case plugin.ToastWarn:
		return theme.ToastWarn
	case plugin.ToastError:
		return theme.ToastError
	}
	return theme.ToastInfo
}

func toastIcon(level plugin.ToastLevel) icons.Name {
	switch level {
	case plugin.ToastSuccess:
		return icons.Success
	case plugin.ToastWarn:
		return icons.Warning
	case plugin.ToastError:
		return icons.Error
	}
	return icons.Info
}

type toastPlacement struct {
	item  *toast
	rect  draw.Rect
	glyph string
	lines []string
}

func (t *Toasts) Draw(c draw.Canvas, now time.Time, reducedMotion bool, avoid ...draw.Rect) {
	placed := t.place(c, now, reducedMotion, avoid)
	t.markShown(placed)
	placed = t.place(c, now, reducedMotion, avoid)
	t.markShown(placed)
	for _, p := range placed {
		t.drawToast(c, p.item, p.rect, p.glyph, p.lines, now)
	}
}

func (t *Toasts) markShown(placed []toastPlacement) {
	for _, item := range t.items {
		item.hidden = true
	}
	for _, p := range placed {
		p.item.hidden = false
	}
}

func (t *Toasts) place(c draw.Canvas, now time.Time, reducedMotion bool, avoid []draw.Rect) []toastPlacement {
	_, h := c.Size()
	bottom := h
	if h > 2 {
		bottom = h - 1
	}
	placed := t.layout(c, now, reducedMotion, 0, bottom)
	if !overlapsAny(placed, avoid) {
		return placed
	}
	best := placed
	bestScore := -1
	for _, band := range freeBands(0, bottom, avoid) {
		candidate := t.layout(c, now, reducedMotion, band[0], band[1])
		if overlapsAny(candidate, avoid) {
			continue
		}
		if score := 2*len(candidate) + boolInt(band[1] == bottom); score > bestScore {
			best, bestScore = candidate, score
		}
	}
	return best
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func freeBands(top, bottom int, avoid []draw.Rect) [][2]int {
	bands := [][2]int{{top, bottom}}
	for _, r := range avoid {
		if r.Empty() {
			continue
		}
		var next [][2]int
		for _, b := range bands {
			if r.Bottom() <= b[0] || r.Y >= b[1] {
				next = append(next, b)
				continue
			}
			if r.Y > b[0] {
				next = append(next, [2]int{b[0], r.Y})
			}
			if r.Bottom() < b[1] {
				next = append(next, [2]int{r.Bottom(), b[1]})
			}
		}
		bands = next
	}
	return bands
}

func overlapsAny(placed []toastPlacement, avoid []draw.Rect) bool {
	for _, p := range placed {
		for _, r := range avoid {
			if !r.Empty() && !p.rect.Intersect(r).Empty() {
				return true
			}
		}
	}
	return false
}

func (t *Toasts) layout(c draw.Canvas, now time.Time, reducedMotion bool, top, bottom int) []toastPlacement {
	w, _ := c.Size()
	var placed []toastPlacement
	keyed := t.keyTarget(now)
	for i := len(t.items) - 1; i >= 0; i-- {
		item := t.items[i]
		if item.gone(now) || (reducedMotion && item.leaving(now)) {
			continue
		}
		room := min(toastMaxLines, bottom-top)
		glyph := c.Icon(toastIcon(item.level))
		textW := min(toastMaxWidth, w-1) - 3 - draw.TextWidth(glyph)
		if textW < toastMinText || room < 1 {
			break
		}
		textRoom := room
		if item.run != nil {
			textRoom = max(1, room-1)
		}
		lines := toastLines(c.Icons().Label(item.text), textW, textRoom, c.Icon(icons.Ellipsis))
		if item.run != nil && room == 1 {
			lines = nil
		}
		if item.run != nil && len(lines) < room {
			lines = append(lines, clampLines([]string{item.actionLine(c.Icon(icons.ChevronRight), item == keyed)}, 1, textW, c.Icon(icons.Ellipsis))[0])
		}
		boxW := 3 + draw.TextWidth(glyph) + widestLine(lines)
		y := bottom - len(lines)
		x := w - 1 - boxW
		if !reducedMotion {
			x += int(item.hiddenFraction(now)*float64(boxW+1) + 0.5)
		}
		placed = append(placed, toastPlacement{item: item, rect: draw.Rect{X: x, Y: y, W: boxW, H: len(lines)}, glyph: glyph, lines: lines})
		bottom = y - 1
	}
	return placed
}

func (t *Toasts) drawToast(c draw.Canvas, item *toast, r draw.Rect, glyph string, lines []string, now time.Time) {
	st := c.Style(toastRole(item.level))
	c.Fill(r, st)
	textX := r.X + 1 + c.Text(r.X+1, r.Y, glyph, st) + 1
	actionRow := -1
	if item.run != nil {
		actionRow = r.Y + len(lines) - 1
	}
	for i, line := range lines {
		lineStyle := st
		if r.Y+i == actionRow {
			lineStyle.Attr |= draw.Bold
			lineStyle.Underline = draw.UnderlineSingle
		}
		c.Text(textX, r.Y+i, line, lineStyle)
	}
	c.OnMouse(r, func(e draw.MouseEvent) {
		if e.Action != draw.MousePress || item.leaving(now) {
			return
		}
		item.expires = now
		if item.run != nil && r.Y+e.Y == actionRow {
			item.run()
		}
	})
}

func toastLines(text string, width, maxLines int, ellipsis string) []string {
	lines := WrapText(text, width)
	for len(lines) > maxLines {
		shorter, ok := shortenLongestPath(text, ellipsis)
		if !ok {
			break
		}
		text, lines = shorter, WrapText(shorter, width)
	}
	return clampLines(lines, maxLines, width, ellipsis)
}

func shortenLongestPath(text, ellipsis string) (string, bool) {
	words := strings.Split(text, " ")
	longest, longestW := -1, 0
	for i, word := range words {
		if w := draw.TextWidth(word); w > longestW && len(pathPieces(word)) > 2 {
			longest, longestW = i, w
		}
	}
	if longest < 0 {
		return text, false
	}
	pieces := pathPieces(words[longest])
	middle := 1
	if pieces[1] == ellipsis+"/" || pieces[1] == ellipsis+"\\" {
		middle = 2
	}
	if middle >= len(pieces)-1 {
		pieces = append([]string{ellipsis + pieces[1][len(pieces[1])-1:]}, pieces[2:]...)
	} else {
		sep := pieces[middle][len(pieces[middle])-1:]
		pieces = append(append(pieces[:1:1], ellipsis+sep), pieces[middle+1:]...)
	}
	words[longest] = strings.Join(pieces, "")
	return strings.Join(words, " "), true
}
