package theme

import "math"

type Spec struct {
	ID, Name, Family string
	Collection       string
	Dark             bool
	HighContrast     bool
	Animation        Animation

	Stripes []Color

	Accents []Color

	Tint Color

	Background, Foreground Color

	ExactAccents bool

	Seeds map[Role]Color

	Paint map[Role]Style
}

type levels struct {
	app, editor, sidebar, current, sel, raised, raised2, hover, status float64
	code, inline, input, tooltip, button, shadow, backdrop             float64
	bgC, selC                                                          float64
	text, strong, muted, dim, faint                                    float64
	accentLo, accentHi, accentC                                        float64
	neutralLo, neutralHi                                               float64
	softL, softC                                                       float64
}

var (
	darkLevels = levels{
		app: 0.145, editor: 0.175, sidebar: 0.16, current: 0.215, sel: 0.30,
		raised: 0.225, raised2: 0.31, hover: 0.205, status: 0.21,
		code: 0.15, inline: 0.245, input: 0.135, tooltip: 0.27, button: 0.29,
		shadow: 0.09, backdrop: 0.11,
		bgC: 0.022, selC: 0.06,
		text: 0.93, strong: 0.985, muted: 0.76, dim: 0.60, faint: 0.36,
		accentLo: 0.72, accentHi: 0.88, accentC: 0.17,
		neutralLo: 0.70, neutralHi: 0.97,
		softL: 0.40, softC: 0.09,
	}
	lightLevels = levels{
		app: 0.95, editor: 0.985, sidebar: 0.965, current: 0.955, sel: 0.895,
		raised: 0.975, raised2: 0.895, hover: 0.925, status: 0.925,
		code: 0.962, inline: 0.935, input: 0.995, tooltip: 0.94, button: 0.90,
		shadow: 0.78, backdrop: 0.86,
		bgC: 0.012, selC: 0.045,
		text: 0.25, strong: 0.15, muted: 0.42, dim: 0.54, faint: 0.80,
		accentLo: 0.40, accentHi: 0.52, accentC: 0.19,
		neutralLo: 0.18, neutralHi: 0.48,
		softL: 0.87, softC: 0.08,
	}
	highContrastLevels = levels{
		app: 0, editor: 0, sidebar: 0, current: 0.17, sel: 0.32,
		raised: 0.13, raised2: 0.34, hover: 0.2, status: 0.2,
		code: 0.1, inline: 0.2, input: 0, tooltip: 0.2, button: 0.25,
		shadow: 0, backdrop: 0,
		bgC: 0, selC: 0.11,
		text: 1, strong: 1, muted: 0.9, dim: 0.78, faint: 0.5,
		accentLo: 0.84, accentHi: 0.93, accentC: 0.22,
		neutralLo: 0.84, neutralHi: 1,
		softL: 0.38, softC: 0.12,
	}
	highContrastLightLevels = levels{
		app: 0.94, editor: 1, sidebar: 0.96, current: 0.92, sel: 0.80,
		raised: 0.96, raised2: 0.82, hover: 0.90, status: 0.88,
		code: 0.95, inline: 0.89, input: 1, tooltip: 0.92, button: 0.86,
		shadow: 0.70, backdrop: 0.82,
		bgC: 0, selC: 0.08,
		text: 0, strong: 0, muted: 0.24, dim: 0.36, faint: 0.56,
		accentLo: 0.28, accentHi: 0.42, accentC: 0.22,
		neutralLo: 0, neutralHi: 0.35,
		softL: 0.86, softC: 0.10,
	}
)

const (
	achromatic  = 0.03
	neutralTint = 0.028
)

type builder struct {
	lv      levels
	dark    bool
	hue     float64
	tinted  bool
	bodyMin float64
	exact   bool
	fg      Color

	surfaces []Color
}

func Build(spec Spec) *Theme {
	t := &Theme{
		ID: spec.ID, Name: spec.Name, Family: spec.Family, Collection: spec.Collection,
		Dark: spec.Dark, HighContrast: spec.HighContrast,
		Animation: spec.Animation,
		spec:      spec,
		stripes:   append([]Color(nil), spec.Stripes...),
	}
	b := &builder{dark: spec.Dark, lv: lightLevels}
	if spec.Dark {
		b.lv = darkLevels
	}
	if spec.HighContrast {
		if spec.Dark {
			b.lv = highContrastLevels
		} else {
			b.lv = highContrastLightLevels
		}
	}
	b.bodyMin = t.MinContrast(TierBody)
	b.pickHue(spec)
	b.anchor(spec)
	b.surfaces = []Color{b.surf(b.lv.editor, b.lv.bgC), b.surf(b.lv.current, b.lv.bgC*1.25), b.surf(b.lv.sel, b.lv.selC)}
	if spec.Background.IsSet() {
		b.surfaces[0] = spec.Background
	}

	src := spec.Accents
	if len(src) == 0 {
		src = spec.Stripes
	}
	b.exact = spec.ExactAccents
	t.palette = b.palette(src)
	b.fill(t)
	b.seed(t, spec)
	t.enforce()
	return t
}

func (b *builder) anchor(spec Spec) {
	if bg := spec.Background; bg.IsSet() {
		l, c, h := bg.OKLCH()
		d := l - b.lv.editor
		for _, f := range []*float64{
			&b.lv.app, &b.lv.editor, &b.lv.sidebar, &b.lv.current, &b.lv.sel, &b.lv.raised, &b.lv.raised2,
			&b.lv.hover, &b.lv.status, &b.lv.code, &b.lv.inline, &b.lv.input, &b.lv.tooltip, &b.lv.button,
			&b.lv.shadow, &b.lv.backdrop,
		} {
			*f = math.Min(1, math.Max(0, *f+d))
		}
		if b.dark {
			if spec.HighContrast {
				if b.lv.editor >= 0.08 {
					b.lv.app = math.Max(0, b.lv.editor-0.025)
					b.lv.sidebar = math.Max(0, b.lv.editor-0.01)
					b.lv.current = math.Min(0.24, b.lv.editor+0.05)
					b.lv.hover = math.Min(0.24, b.lv.editor+0.04)
					b.lv.sel = math.Min(0.32, b.lv.editor+0.12)
					b.lv.raised = math.Min(0.24, b.lv.editor+0.04)
					b.lv.raised2 = math.Min(0.33, b.lv.editor+0.13)
					b.lv.status = math.Min(0.25, b.lv.editor+0.05)
					b.lv.code = math.Max(0, b.lv.editor-0.02)
					b.lv.inline = math.Min(0.26, b.lv.editor+0.06)
					b.lv.tooltip = math.Min(0.26, b.lv.editor+0.06)
					b.lv.button = math.Min(0.28, b.lv.editor+0.08)
				}
			} else {
				b.lv.current, b.lv.hover, b.lv.sel = b.lv.editor+0.035, b.lv.editor+0.03, b.lv.editor+0.08
			}
		}
		b.lv.bgC = c
		b.lv.selC = math.Max(b.lv.selC, c*1.5)
		if c >= 0.005 {
			b.hue, b.tinted = h, true
		}
	}
	if fg := spec.Foreground; fg.IsSet() {
		l, _, _ := fg.OKLCH()
		d := l - b.lv.text
		for _, f := range []*float64{&b.lv.text, &b.lv.strong, &b.lv.muted, &b.lv.dim, &b.lv.faint} {
			*f = math.Min(1, math.Max(0, *f+d))
		}
		b.fg = fg
	}
}

func (b *builder) seed(t *Theme, spec Spec) {
	if b.fg.IsSet() {
		for _, r := range []Role{Text, CodePlain, CodeVariable, MDItalic, MDFrontMatterValue} {
			t.styles[r].FG = b.fg
		}
		for _, r := range []Role{AppBG, EditorBG, StatusBar, Input, Button, Tooltip, Dialog, MenuItem, MenuBar, PickerItem, SidebarItem, TabHover} {
			t.styles[r].FG = b.fg
		}
	}
	if spec.Background.IsSet() {
		t.styles[MenuItemDisabled].Italic = true
	}
	for r, c := range spec.Seeds {
		if r >= 0 && r < roleCount && c.IsSet() {
			t.styles[r].FG = c
		}
	}
	for from, to := range map[Role]Role{CodeInserted: GitAdded, CodeDeleted: GitDeleted} {
		if c, ok := spec.Seeds[from]; ok && c.IsSet() {
			t.styles[to].FG = c
		}
	}
	for r, p := range spec.Paint {
		if r < 0 || r >= roleCount {
			continue
		}
		s := &t.styles[r]
		if p.FG.IsSet() {
			s.FG = p.FG
		}
		if p.BG.IsSet() {
			s.BG = p.BG
		}
		if p.UnderlineColor.IsSet() {
			s.UnderlineColor = p.UnderlineColor
		}
	}
}

func (b *builder) pickHue(spec Spec) {
	if spec.Tint.IsSet() {
		if _, c, h := spec.Tint.OKLCH(); c >= achromatic {
			b.hue, b.tinted = h, true
			return
		}
	}
	best := achromatic
	for _, s := range spec.Stripes {
		if _, c, h := s.OKLCH(); c >= best {
			best, b.hue, b.tinted = c, h, true
		}
	}
}

func (b *builder) tabSurfaces() (strip, inactive, tabHover, active Color) {
	lv := b.lv
	switch {
	case lv.editor == 0 && lv.app == 0:
		return b.surf(0, 0), b.surf(0.12, lv.bgC), b.surf(0.18, lv.bgC), b.surf(0.24, lv.bgC)
	case b.dark:
		stripL := math.Max(0, lv.app-0.025)
		inactiveL := math.Max(stripL+0.035, lv.sidebar)
		activeL := math.Min(1, lv.editor+0.065)
		hoverL := (inactiveL + activeL) / 2
		return b.surf(stripL, lv.bgC),
			b.surf(inactiveL, lv.bgC),
			b.surf(hoverL, lv.bgC*1.2),
			b.surf(activeL, lv.bgC*1.35)
	}
	stripL := math.Max(0, lv.status-0.04)
	inactiveL := math.Max(stripL+0.035, lv.editor-0.06)
	activeL := lv.editor
	hoverL := (inactiveL + activeL) / 2
	return b.surf(stripL, lv.bgC*1.6),
		b.surf(inactiveL, lv.bgC*1.25),
		b.surf(hoverL, lv.bgC*1.15),
		b.surf(activeL, lv.bgC)
}

func (b *builder) surf(l, c float64) Color {
	if !b.tinted {
		c = 0
	}
	return FromOKLCH(l, c, b.hue)
}

func (b *builder) accent(c Color) Color {
	if b.exact {
		return c.WithContrast(b.bodyMin, b.surfaces...)
	}
	l, ch, h := c.OKLCH()
	if ch < achromatic {
		return b.surf(b.lv.neutralLo+(b.lv.neutralHi-b.lv.neutralLo)*l, neutralTint).
			WithContrast(b.bodyMin, b.surfaces...)
	}
	l = math.Min(b.lv.accentHi, math.Max(b.lv.accentLo, l))
	return FromOKLCH(l, math.Min(ch, b.lv.accentC), h).WithContrast(b.bodyMin, b.surfaces...)
}

func (b *builder) palette(src []Color) [6]Color {
	var base []Color
	seen := map[Color]bool{}
	for _, s := range src {
		if !s.IsSet() || seen[s] {
			continue
		}
		seen[s] = true

		if l, ch, _ := s.OKLCH(); ch < achromatic && ((b.dark && l < 0.4) || (!b.dark && l > 0.9)) {
			continue
		}
		base = append(base, b.accent(s))
	}
	if len(base) == 0 {
		base = []Color{b.surf(b.lv.text, 0.012)}
	}
	n := len(base)
	cands := append([]Color(nil), base...)
	for i := range base {
		cands = append(cands, b.accent(base[i].Mix(base[(i+1)%n], 0.5)))
	}
	for i := range base {
		for j := i + 2; j < n; j++ {
			cands = append(cands, b.accent(base[i].Mix(base[j], 0.5)))
		}
	}
	span := b.lv.accentHi - b.lv.accentLo
	for _, c := range base {
		l, ch, h := c.OKLCH()
		for _, d := range []float64{span, -span, span / 2, -span / 2} {
			nl := math.Min(b.lv.neutralHi, math.Max(b.lv.accentLo, l+d))
			if !b.dark {
				nl = math.Min(b.lv.accentHi, math.Max(b.lv.neutralLo, l+d))
			}
			cands = append(cands, FromOKLCH(nl, ch*0.7, h).WithContrast(b.bodyMin, b.surfaces...))
		}
	}
	for _, d := range []float64{35, -35, 70, -70} {
		for _, c := range base {
			l, ch, h := c.OKLCH()
			if ch >= achromatic {
				cands = append(cands, FromOKLCH(l, ch, h+d).WithContrast(b.bodyMin, b.surfaces...))
			}
		}
	}

	var out []Color
	for _, threshold := range []float64{0.07, 0.05, 0.035, 0.02, -1} {
		for _, c := range cands {
			if len(out) == 6 {
				break
			}
			far := true
			for _, o := range out {
				if Distance(o, c) < threshold {
					far = false
					break
				}
			}
			if far {
				out = append(out, c)
			}
		}
	}
	var p [6]Color
	copy(p[:], out)
	return p
}

const chromeHueReach = 45

func hueGap(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 180 {
		d = 360 - d
	}
	return d
}

func (b *builder) leadWithTint(vivids []Color) []Color {
	if !b.tinted {
		return vivids
	}
	lead, nearest := 0, chromeHueReach+1.0
	for i, c := range vivids {
		_, ch, h := c.OKLCH()
		if d := hueGap(h, b.hue); ch >= 0.04 && d < nearest {
			lead, nearest = i, d
		}
	}
	if nearest > chromeHueReach {
		return vivids
	}
	return append(append([]Color(nil), vivids[lead:]...), vivids[:lead]...)
}

func (b *builder) readableUnder(bg Color, l, c, h float64, toward float64, inks []Color) Color {
	fits := func(x Color) bool {
		for _, ink := range inks {
			if Contrast(ink, x) < b.bodyMin {
				return false
			}
		}
		return true
	}
	for step := 0; step <= 20 && !fits(bg); step++ {
		bg = FromOKLCH(l+(toward-l)*float64(step)/20, c, h)
	}
	return bg
}

func (b *builder) fill(t *Theme) {
	lv := b.lv
	p := t.palette

	var vivids []Color
	for _, c := range p {
		if _, ch, _ := c.OKLCH(); ch >= 0.04 {
			vivids = append(vivids, c)
		}
	}
	if len(vivids) == 0 {
		vivids = p[:]
	}
	vivids = b.leadWithTint(vivids)
	vivid := func(k int) Color { return vivids[k%len(vivids)] }

	editor, current, sel := b.surfaces[0], b.surfaces[1], b.surfaces[2]
	app := b.surf(lv.app, lv.bgC)
	sidebar := b.surf(lv.sidebar, lv.bgC)
	raised := b.surf(lv.raised, lv.bgC*1.25)
	raised2 := b.surf(lv.raised2, lv.selC)
	status := b.surf(lv.status, lv.bgC*1.6)
	codeBG := b.surf(lv.code, lv.bgC)
	inlineBG := b.surf(lv.inline, lv.bgC*1.4)
	inputBG := b.surf(lv.input, lv.bgC)
	tooltipBG := b.surf(lv.tooltip, lv.bgC*1.4)
	buttonBG := b.surf(lv.button, lv.bgC*1.6)

	text := b.surf(lv.text, 0.012)
	strong := b.surf(lv.strong, 0.008)
	muted := b.surf(lv.muted, 0.02)
	dim := b.surf(lv.dim, 0.025)
	faint := b.surf(lv.faint, 0.03)

	sem := func(hue float64) Color {
		return FromOKLCH((lv.accentLo+lv.accentHi)/2, 0.16, hue).WithContrast(b.bodyMin, b.surfaces...)
	}
	red, amber, green, blue := sem(25), sem(80), sem(150), sem(250)

	soft := func(c Color) Color {
		_, ch, h := c.OKLCH()
		return FromOKLCH(lv.softL, math.Min(ch, lv.softC), h)
	}

	findHue := vivid(2)
	if b.tinted {
		best := -1.0
		for _, c := range vivids {
			_, _, h := c.OKLCH()
			d := hueGap(h, b.hue)
			if d > best+25 {
				best, findHue = d, c
			}
		}
	}
	findL := lv.softL - 0.07
	if b.dark {
		findL = lv.softL + 0.06
	}
	_, findC, findH := findHue.OKLCH()
	findBG := FromOKLCH(findL, math.Min(findC, lv.softC+0.03), findH)
	if t.HighContrast {
		toward := lv.sel
		if !b.dark {
			toward = lv.editor
		}
		findBG = b.readableUnder(findBG, findL, math.Min(findC, lv.softC+0.03), findH, toward, append([]Color{text}, p[:]...))
	}
	fg := func(c Color) Style { return Style{FG: c} }
	on := func(c, bg Color) Style { return Style{FG: c, BG: bg} }
	solid := func(c Color) Style { return Style{FG: editor, BG: c} }
	bold := func(s Style) Style { s.Bold = true; return s }
	italic := func(s Style) Style { s.Italic = true; return s }
	under := func(s Style, u UnderlineStyle) Style { s.Underline = u; return s }
	squiggle := func(s Style, c Color, u UnderlineStyle) Style {
		s.Underline, s.UnderlineColor = u, c
		return s
	}

	s := &t.styles
	s[AppBG] = on(text, app)
	s[EditorBG] = on(text, editor)
	s[Text] = fg(text)
	s[TextMuted] = fg(muted)
	s[LineNumber] = fg(dim)
	s[LineNumberActive] = bold(fg(vivid(0)))
	s[CurrentLine] = Style{BG: current}
	s[Selection] = Style{BG: sel}
	s[Cursor] = solid(vivid(0))
	s[FindMatch] = on(text, findBG)
	s[FindMatchActive] = bold(solid(findHue))
	s[MatchingBracket] = bold(on(strong, soft(vivid(0))))
	s[IndentGuide] = fg(faint)
	s[Whitespace] = fg(faint)
	s[ScrollbarTrack] = on(faint, editor)
	s[ScrollbarThumb] = on(dim, editor)
	s[Border] = fg(dim)
	s[BorderFocused] = fg(vivid(0))

	strip, tabInactive, tabHover, tabActive := b.tabSurfaces()
	s[MenuBar] = on(text, status)
	s[MenuItem] = on(text, raised)
	s[MenuItemSelected] = on(strong, raised2)
	s[MenuItemDisabled] = on(dim, raised)
	s[MenuShortcut] = on(muted, raised)
	s[TabBar] = on(muted, strip)
	s[TabActive] = bold(on(strong, tabActive))
	s[TabActive].UnderlineColor = vivid(0)
	s[TabInactive] = on(muted, tabInactive)
	s[TabModified] = fg(vivid(1))
	s[TabHover] = on(text, tabHover)
	s[Sidebar] = on(muted, sidebar)
	s[SidebarItem] = on(text, sidebar)
	s[SidebarItemSelected] = bold(on(strong, raised2))
	s[SidebarDirectory] = on(vivid(0), sidebar)
	s[StatusBar] = on(text, status)
	s[StatusMode] = bold(solid(vivid(0)))
	s[StatusAccent] = solid(vivid(1))
	s[StatusMuted] = on(muted, status)
	s[Dialog] = on(text, raised)
	s[DialogBorder] = on(vivid(0), raised)
	s[DialogTitle] = bold(on(vivid(0), raised))
	s[DialogShadow] = Style{BG: b.surf(lv.shadow, lv.bgC)}
	s[Dim] = Style{FG: b.surf(lv.dim, 0.015), BG: b.surf(lv.backdrop, lv.bgC), Faint: true}
	s[Input] = on(text, inputBG)
	s[InputPlaceholder] = italic(on(dim, inputBG))
	s[PickerItem] = on(text, raised)
	s[PickerItemSelected] = on(strong, raised2)
	s[PickerMatch] = bold(fg(vivid(1)))
	s[Button] = on(text, buttonBG)
	s[ButtonFocused] = bold(solid(vivid(0)))
	s[ButtonDanger] = bold(solid(red))
	s[Tooltip] = on(text, tooltipBG)
	s[ToastInfo] = solid(blue)
	s[ToastSuccess] = solid(green)
	s[ToastWarn] = solid(amber)
	s[ToastError] = bold(solid(red))
	s[LinkHover] = under(fg(vivid(0)), UnderlineSingle)

	for i := range 6 {
		s[MDHeading1+Role(i)] = bold(fg(p[i]))
	}
	s[MDHeadingMarker] = fg(dim)
	s[MDBold] = bold(fg(strong))
	s[MDItalic] = italic(fg(text))
	s[MDBoldItalic] = bold(italic(fg(strong)))
	s[MDStrikethrough] = Style{FG: muted, Strike: true}
	s[MDHighlight] = on(strong, soft(vivid(3)))
	s[MDInlineCode] = on(p[4], inlineBG)
	s[MDCodeBlock] = on(text, codeBG)
	s[MDCodeFence] = fg(dim)
	s[MDCodeInfo] = italic(fg(p[3]))
	s[MDBlockquoteMarker] = fg(p[1])
	s[MDBlockquote] = italic(fg(muted))
	s[MDCallout] = bold(fg(p[2]))
	s[MDListMarker] = bold(fg(p[0]))
	s[MDOrderedMarker] = fg(p[1])
	s[MDTaskUnchecked] = fg(p[2])
	s[MDTaskChecked] = fg(green)
	s[MDTaskCheckedText] = Style{FG: dim, Strike: true}
	s[MDLinkText] = under(fg(vivid(1)), UnderlineSingle)
	s[MDLinkURL] = fg(dim)
	s[MDWikilink] = fg(vivid(0))
	s[MDWikilinkBroken] = under(fg(red), UnderlineDashed)
	s[MDEmbed] = italic(fg(vivid(2)))
	s[MDTag] = fg(p[3])
	s[MDFootnote] = fg(p[4])
	s[MDTablePipe] = fg(dim)
	s[MDTableHeader] = bold(fg(p[0]))
	s[MDTableDelimiter] = fg(dim)
	s[MDHorizontalRule] = fg(dim)
	s[MDHTML] = fg(muted)
	s[MDFrontMatterKey] = fg(p[1])
	s[MDFrontMatterValue] = fg(text)
	s[MDFrontMatterFence] = fg(dim)
	s[MDMath] = fg(p[5])
	s[MDEscape] = fg(p[5])
	s[MDSyntaxMarker] = fg(dim)

	s[CodeKeyword] = fg(p[0])
	s[CodeString] = fg(p[3])
	s[CodeNumber] = fg(p[1])
	s[CodeComment] = italic(fg(muted))
	s[CodeFunction] = fg(p[4])
	s[CodeType] = fg(p[2])
	s[CodeOperator] = fg(p[5])
	s[CodePunctuation] = fg(dim)
	s[CodeVariable] = fg(text)
	s[CodePlain] = fg(text)
	s[CodeConstant] = fg(p[1])
	s[CodeBuiltin] = fg(p[4])
	s[CodeTag] = fg(p[0])
	s[CodeAttribute] = fg(p[2])
	s[CodeProperty] = fg(p[4])
	s[CodeEscape] = fg(p[5])
	s[CodeRegex] = fg(p[1])
	s[CodeInserted] = fg(green)
	s[CodeDeleted] = fg(red)
	s[CodeHeading] = bold(fg(p[0]))

	s[DiagSpelling] = squiggle(Style{}, red, UnderlineCurly)
	s[DiagGrammar] = squiggle(Style{}, blue, UnderlineDotted)
	s[DiagInfo] = squiggle(fg(blue), blue, UnderlineDotted)
	s[DiagWarning] = squiggle(fg(amber), amber, UnderlineCurly)
	s[DiagError] = squiggle(fg(red), red, UnderlineCurly)
	s[GutterInfo] = fg(blue)
	s[GutterWarning] = fg(amber)
	s[GutterError] = fg(red)
	s[GitAdded] = fg(green)
	s[GitModified] = fg(amber)
	s[GitDeleted] = fg(red)
	s[GitUntracked] = fg(FromOKLCH((lv.accentLo+lv.accentHi)/2, 0.09, 205).WithContrast(b.bodyMin, b.surfaces...))
	s[GitConflict] = bold(fg(sem(355)))
	s[GitIgnored] = fg(dim)
}
