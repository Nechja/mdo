package studio

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
	"unicode"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

const (
	qaSweepBodyContrast   = 4.5
	qaSweepDimContrast    = 3.0
	qaSweepGlyphContrast  = 3.0
	qaSweepRuleContrast   = 1.5
	qaSweepStateDistance  = 0.045
	qaSweepSubtleDistance = 0.02
	qaSweepBlendTolerance = 2.5
)

type qaSweepIssue struct {
	theme, surface, kind string
	x, y                 int
	text                 string
	fg, bg               rig.Color
	ratio, want          float64
	count                int
}

type qaSweepAudit struct {
	th       *theme.Theme
	palette  []theme.Color
	grounds  []theme.Color
	dim      map[theme.Color]bool
	faint    map[theme.Color]bool
	extra    []theme.Color
	verdict  map[rig.Color]bool
	issues   map[string]*qaSweepIssue
	order    []string
	shadowed map[string]int
	cells    int
	lowest   qaSweepIssue
}

func qaSweepNewAudit(th *theme.Theme) *qaSweepAudit {
	a := &qaSweepAudit{th: th, dim: map[theme.Color]bool{}, faint: map[theme.Color]bool{}, verdict: map[rig.Color]bool{}, issues: map[string]*qaSweepIssue{}, shadowed: map[string]int{}}
	seen := map[theme.Color]bool{}
	add := func(list *[]theme.Color, c theme.Color) {
		if c.IsSet() && !seen[c] {
			seen[c] = true
			*list = append(*list, c)
		}
	}
	seenGround := map[theme.Color]bool{}
	for _, r := range theme.Roles() {
		st := th.Style(r)
		add(&a.palette, st.FG)
		add(&a.palette, st.BG)
		add(&a.palette, st.UnderlineColor)
		if st.BG.IsSet() && !seenGround[st.BG] {
			seenGround[st.BG] = true
			a.grounds = append(a.grounds, st.BG)
		}
	}
	for _, c := range th.Stripes() {
		add(&a.palette, c)
	}
	for i, c := range th.Accents() {
		add(&a.palette, c)
		add(&a.palette, th.FaintAccent(i))
	}
	body := map[theme.Color]bool{}
	for _, p := range theme.Pairings() {
		if p.Underline {
			continue
		}
		fg := th.Style(p.Role).FG
		switch p.Tier {
		case theme.TierBody:
			body[fg] = true
		case theme.TierDim:
			a.dim[fg] = true
		case theme.TierFaint:
			a.faint[fg] = true
		}
	}
	a.dim[th.Style(theme.Dim).FG] = true
	for c := range body {
		delete(a.dim, c)
		delete(a.faint, c)
	}
	return a
}

func qaSweepThemeColor(c rig.Color) theme.Color { return theme.RGB(c.R, c.G, c.B) }

func qaSweepRGBDistance(a, b theme.Color) float64 {
	ar, ag, ab := a.RGB8()
	br, bg, bb := b.RGB8()
	return math.Sqrt(qaSweepSq(float64(ar)-float64(br)) + qaSweepSq(float64(ag)-float64(bg)) + qaSweepSq(float64(ab)-float64(bb)))
}

func qaSweepSq(v float64) float64 { return v * v }

func qaSweepSegmentDistance(c, a, b theme.Color) float64 {
	cr, cg, cb := c.RGB8()
	ar, ag, ab := a.RGB8()
	br, bg, bb := b.RGB8()
	px, py, pz := float64(cr)-float64(ar), float64(cg)-float64(ag), float64(cb)-float64(ab)
	dx, dy, dz := float64(br)-float64(ar), float64(bg)-float64(ag), float64(bb)-float64(ab)
	length := dx*dx + dy*dy + dz*dz
	if length == 0 {
		return math.Sqrt(px*px + py*py + pz*pz)
	}
	t := math.Min(1, math.Max(0, (px*dx+py*dy+pz*dz)/length))
	return math.Sqrt(qaSweepSq(px-t*dx) + qaSweepSq(py-t*dy) + qaSweepSq(pz-t*dz))
}

func (a *qaSweepAudit) derivable(c rig.Color) bool {
	if c.Default {
		return false
	}
	if v, ok := a.verdict[c]; ok {
		return v
	}
	v := a.derive(qaSweepThemeColor(c))
	a.verdict[c] = v
	return v
}

func (a *qaSweepAudit) derive(c theme.Color) bool {
	for _, p := range append(a.palette, a.extra...) {
		if qaSweepRGBDistance(c, p) <= qaSweepBlendTolerance {
			return true
		}
	}
	for _, ground := range a.grounds {
		for _, p := range append(a.palette, a.extra...) {
			if qaSweepSegmentDistance(c, ground, p) <= qaSweepBlendTolerance {
				return true
			}
		}
	}
	text := a.th.Style(theme.Text).FG
	for _, p := range a.palette {
		if qaSweepSegmentDistance(c, text, p) <= qaSweepBlendTolerance {
			return true
		}
	}
	for i, x := range a.extra {
		for _, y := range a.extra[i+1:] {
			if qaSweepSegmentDistance(c, x, y) <= qaSweepBlendTolerance {
				return true
			}
		}
	}
	return a.striped(c)
}

func (a *qaSweepAudit) striped(c theme.Color) bool {
	stripes := a.th.Stripes()
	for _, s := range stripes {
		if qaSweepRGBDistance(c, s) <= 6 {
			return true
		}
	}
	for i := 0; i+1 < len(stripes); i++ {
		for step := 0; step <= 256; step++ {
			if qaSweepRGBDistance(c, stripes[i].Mix(stripes[i+1], float64(step)/256)) <= 6 {
				return true
			}
		}
	}
	return false
}

func (a *qaSweepAudit) themed(c theme.Color) bool {
	for _, p := range a.palette {
		if p == c {
			return true
		}
	}
	return false
}

func (a *qaSweepAudit) shaded(fg theme.Color) bool {
	shadow := a.th.Style(theme.DialogShadow).BG
	sr, sg, sb := shadow.RGB8()
	mix := func(from, to uint8) uint8 { return uint8(float64(from) + (float64(to)-float64(from))*0.65 + 0.5) }
	for _, p := range a.palette {
		pr, pg, pb := p.RGB8()
		if qaSweepRGBDistance(fg, theme.RGB(mix(pr, sr), mix(pg, sg), mix(pb, sb))) <= qaSweepBlendTolerance {
			return true
		}
	}
	return false
}

func (a *qaSweepAudit) swatch(bg theme.Color) bool {
	for _, c := range a.extra {
		if c == bg {
			return true
		}
	}
	return false
}

func (a *qaSweepAudit) allow(extra ...theme.Color) {
	a.extra = extra
	a.verdict = map[rig.Color]bool{}
}

func qaSweepGlyphKind(content string) string {
	text := false
	for _, r := range content {
		switch {
		case r == ' ' || r == 0 || r == ' ':
		case r >= 0x2580 && r <= 0x259f:
			return "field"
		case r >= 0x2500 && r <= 0x257f:
			if !text {
				return "rule"
			}
		case r >= 0x25a0 && r <= 0x25ff, r >= 0x2190 && r <= 0x21ff,
			r >= 0x2800 && r <= 0x28ff, r >= 0xe000 && r <= 0xf8ff, r >= 0xf0000, r >= 0x2300 && r <= 0x23ff,
			r >= 0x2600 && r <= 0x27bf, r >= 0x1f000:
			if !text {
				return "glyph"
			}
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			text = true
		}
	}
	if text {
		return "text"
	}
	return "blank"
}

func qaSweepContext(s *rig.Screen, x, y int) string {
	cols, _ := s.Size()
	var b strings.Builder
	for i := max(0, x-6); i < min(cols, x+14); i++ {
		c := s.Cell(i, y)
		if c.Width == 0 {
			continue
		}
		if c.Content == "" {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(c.Content)
	}
	return strings.TrimSpace(b.String())
}

func (a *qaSweepAudit) report(surface, kind string, s *rig.Screen, x, y int, fg, bg rig.Color, ratio float64) {
	key := fmt.Sprintf("%s|%s|%s|%s", surface, kind, fg, bg)
	if issue, ok := a.issues[key]; ok {
		issue.count++
		return
	}
	a.issues[key] = &qaSweepIssue{theme: a.th.ID, surface: surface, kind: kind, x: x, y: y, text: qaSweepContext(s, x, y), fg: fg, bg: bg, ratio: ratio, count: 1}
	a.order = append(a.order, key)
}

func (a *qaSweepAudit) fail(surface, kind, detail string) {
	key := surface + "|" + kind + "|" + detail
	if _, ok := a.issues[key]; ok {
		return
	}
	a.issues[key] = &qaSweepIssue{theme: a.th.ID, surface: surface, kind: kind, x: -1, y: -1, text: detail, count: 1}
	a.order = append(a.order, key)
}

func (a *qaSweepAudit) scan(surface string, s *rig.Screen, skip func(x, y int) bool) {
	cols, rows := s.Size()
	shadow := rigColor(a.th.Style(theme.DialogShadow).BG)
	body, dim := max(qaSweepBodyContrast, a.th.MinContrast(theme.TierBody)), max(qaSweepDimContrast, a.th.MinContrast(theme.TierDim))
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			cell := s.Cell(x, y)
			if cell.Width == 0 || (skip != nil && skip(x, y)) {
				continue
			}
			fg, bg := cell.Fg, cell.Bg
			if cell.Reverse {
				fg, bg = bg, fg
			}
			kind := qaSweepGlyphKind(cell.Content)
			if bg.Default {
				a.report(surface, "default-bg", s, x, y, fg, bg, 0)
				continue
			}
			if !a.derivable(bg) {
				a.report(surface, "foreign-bg", s, x, y, fg, bg, 0)
			}
			if cell.Underlined() && !cell.UnderlineColor.Default && !a.derivable(cell.UnderlineColor) {
				a.report(surface, "foreign-underline", s, x, y, cell.UnderlineColor, bg, 0)
			}
			if kind == "blank" {
				continue
			}
			if fg.Default {
				a.report(surface, "default-fg", s, x, y, fg, bg, 0)
				continue
			}
			if !a.derivable(fg) {
				a.report(surface, "foreign-fg", s, x, y, fg, bg, 0)
			}
			if kind == "field" || (bg == shadow && a.shaded(qaSweepThemeColor(fg))) {
				continue
			}
			want := body
			tfg := qaSweepThemeColor(fg)
			switch {
			case kind == "rule" && a.striped(tfg):
				continue
			case a.faint[tfg] && kind != "text":
				continue
			case a.dim[tfg] || a.faint[tfg]:
				want = dim
			case kind == "rule" && !a.themed(tfg):
				want = qaSweepRuleContrast
			case kind == "glyph" || kind == "rule":
				want = qaSweepGlyphContrast
			}
			if a.swatch(qaSweepThemeColor(bg)) {
				want = min(want, qaSweepBodyContrast)
			}
			ratio := theme.Contrast(tfg, qaSweepThemeColor(bg))
			if kind == "text" {
				a.cells++
				if a.lowest.count == 0 || ratio/want < a.lowest.ratio/a.lowest.want {
					a.lowest = qaSweepIssue{surface: surface, x: x, y: y, text: qaSweepContext(s, x, y), fg: fg, bg: bg, ratio: ratio, want: want, count: 1}
				}
			}
			if ratio < want {
				a.report(surface, fmt.Sprintf("contrast<%.1f", want), s, x, y, fg, bg, ratio)
			}
		}
	}
}

func qaSweepBackground(c rig.Cell) rig.Color {
	if c.Reverse {
		return c.Fg
	}
	return c.Bg
}

func qaSweepForeground(c rig.Cell) rig.Color {
	if c.Reverse {
		return c.Bg
	}
	return c.Fg
}

func qaSweepDistance(a, b rig.Color) float64 {
	if a.Default || b.Default {
		if a.Default == b.Default {
			return 0
		}
		return 1
	}
	return theme.Distance(qaSweepThemeColor(a), qaSweepThemeColor(b))
}

func (a *qaSweepAudit) distinct(surface, what string, got, neighbour rig.Color, want float64) {
	if d := qaSweepDistance(got, neighbour); d < want {
		a.fail(surface, "state", fmt.Sprintf("%s: %s vs %s differ by %.3f, want >= %.3f", what, got, neighbour, d, want))
	}
}

func (a *qaSweepAudit) table() string {
	keys := append([]string(nil), a.order...)
	sort.SliceStable(keys, func(i, j int) bool { return a.issues[keys[i]].surface < a.issues[keys[j]].surface })
	var b strings.Builder
	for _, k := range keys {
		i := a.issues[k]
		if i.x < 0 {
			fmt.Fprintf(&b, "%-18s %-12s %-14s %s\n", i.theme, i.surface, i.kind, i.text)
			continue
		}
		fmt.Fprintf(&b, "%-18s %-12s %-14s %3d,%-2d %-22q fg=%s bg=%s ratio=%.2f x%d\n", i.theme, i.surface, i.kind, i.x, i.y, i.text, i.fg, i.bg, i.ratio, i.count)
	}
	return b.String()
}

func (a *qaSweepAudit) indexedShadow(depth draw.Depth) (rig.Color, map[rig.Color]bool) {
	shadow := a.th.Style(theme.DialogShadow).BG
	sr, sg, sb := shadow.RGB8()
	ground := draw.RGB(sr, sg, sb)
	mix := func(from, to uint8) uint8 { return uint8(float64(from) + (float64(to)-float64(from))*0.65 + 0.5) }
	var bg draw.Color
	fgs := map[rig.Color]bool{}
	for _, p := range a.palette {
		pr, pg, pb := p.RGB8()
		f, b := draw.DownsamplePair(depth, draw.RGB(mix(pr, sr), mix(pg, sg), mix(pb, sb)), ground)
		fgs[rig.RGB(f.R, f.G, f.B)], bg = true, b
	}
	return rig.RGB(bg.R, bg.G, bg.B), fgs
}

func (a *qaSweepAudit) scanIndexed(surface string, s *rig.Screen, depth draw.Depth, skip func(x, y int) bool) {
	cols, rows := s.Size()
	shadowBG, shadowFG := a.indexedShadow(depth)
	shaded := 0
	defer func() { a.shadowed[surface] += shaded }()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			cell := s.Cell(x, y)
			if cell.Width == 0 || (skip != nil && skip(x, y)) || qaSweepGlyphKind(cell.Content) != "text" {
				continue
			}
			fg, bg := qaSweepForeground(cell), qaSweepBackground(cell)
			if fg.Default || bg.Default {
				continue
			}
			ratio := theme.Contrast(qaSweepThemeColor(fg), qaSweepThemeColor(bg))
			if ratio < qaSweepDimContrast && bg == shadowBG && shadowFG[fg] {
				shaded++
				continue
			}
			if ratio < qaSweepDimContrast {
				a.report(surface, "contrast<3.0", s, x, y, fg, bg, ratio)
			}
		}
	}
}

var qaSweepOwnedElsewhere = map[string][]string{}

func (a *qaSweepAudit) forgive(t testing.TB, profile string) {
	var kept []string
	for _, key := range a.order {
		issue := a.issues[key]
		known := false
		for _, text := range qaSweepOwnedElsewhere[profile] {
			known = known || strings.Contains(issue.text, text) || issue.kind == text
		}
		if known {
			t.Logf("known defect outside the theme packages (%s): %s %s %s %q fg=%s bg=%s ratio=%.2f x%d", profile, issue.theme, issue.surface, issue.kind, issue.text, issue.fg, issue.bg, issue.ratio, issue.count)
			delete(a.issues, key)
			continue
		}
		kept = append(kept, key)
	}
	a.order = kept
}
