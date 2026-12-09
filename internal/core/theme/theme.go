package theme

import "fmt"

type UnderlineStyle int

const (
	UnderlineNone UnderlineStyle = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

var underlineNames = []string{"none", "single", "double", "curly", "dotted", "dashed"}

func (u UnderlineStyle) String() string {
	if u < 0 || int(u) >= len(underlineNames) {
		return "none"
	}
	return underlineNames[u]
}

type Style struct {
	FG, BG Color

	UnderlineColor Color
	Underline      UnderlineStyle
	Bold           bool
	Italic         bool
	Strike         bool
	Faint          bool
}

type Theme struct {
	ID string

	Name string

	Family     string
	Collection string
	Dark       bool

	HighContrast bool

	spec    Spec
	stripes []Color
	palette [6]Color
	styles  [roleCount]Style

	pinned [roleCount]bool
}

func (t *Theme) Style(r Role) Style {
	if r < 0 || r >= roleCount {
		return Style{}
	}
	return t.styles[r]
}

func (t *Theme) StyleByName(name string) (Style, bool) {
	r, ok := RoleByName(name)
	if !ok {
		return Style{}, false
	}
	return t.styles[r], true
}

func (t *Theme) On(r, surface Role) Style {
	s := t.Style(r)
	if !s.BG.IsSet() {
		s.BG = t.Style(surface).BG
	}
	return s
}

func (t *Theme) Stripes() []Color {
	return append([]Color(nil), t.stripes...)
}

func (t *Theme) StripeBar(width int) []Color {
	if width <= 0 || len(t.stripes) == 0 {
		return nil
	}
	out := make([]Color, width)
	for i := range out {
		out[i] = t.stripes[i*len(t.stripes)/width]
	}
	return out
}

func (t *Theme) StripeGradient(width int) []Color {
	n := len(t.stripes)
	if width <= 0 || n == 0 {
		return nil
	}
	out := make([]Color, width)
	for i := range out {
		if n == 1 || width == 1 {
			out[i] = t.stripes[0]
			continue
		}
		pos := float64(i) / float64(width-1) * float64(n-1)
		k := min(int(pos), n-2)
		out[i] = t.stripes[k].Mix(t.stripes[k+1], pos-float64(k))
	}
	return out
}

func (t *Theme) Accents() []Color {
	return append([]Color(nil), t.palette[:]...)
}

func (t *Theme) Accent(i int) Color {
	return t.palette[((i%6)+6)%6]
}

func (t *Theme) FaintAccent(i int) Color {
	bg := t.styles[EditorBG].BG
	if !bg.IsSet() {
		return t.Accent(i)
	}
	return t.Accent(i).Mix(bg, 0.62)
}

type Tier int

const (
	TierBody Tier = iota

	TierDim

	TierFaint
)

func (t *Theme) MinContrast(tier Tier) float64 {
	if t.HighContrast {
		return [...]float64{7, 4.5, 3}[tier]
	}
	return [...]float64{4.5, 3, 1.5}[tier]
}

type Pairing struct {
	Role      Role
	On        Role
	Underline bool
	Tier      Tier
}

func Pairings() []Pairing {
	return append([]Pairing(nil), pairings...)
}

var pairings = buildPairings()

func buildPairings() []Pairing {
	var ps []Pairing

	add := func(tier Tier, underline bool, on []Role, roles ...Role) {
		for _, r := range roles {
			if on == nil {
				ps = append(ps, Pairing{r, r, underline, tier})
				continue
			}
			for _, o := range on {
				ps = append(ps, Pairing{r, o, underline, tier})
			}
		}
	}

	editor := []Role{EditorBG, CurrentLine, Selection}
	gutter := []Role{EditorBG, CurrentLine}
	code := []Role{MDCodeBlock, CurrentLine, Selection}

	add(TierBody, false, editor,
		Text, TextMuted, LinkHover,
		MDHeading1, MDHeading2, MDHeading3, MDHeading4, MDHeading5, MDHeading6,
		MDBold, MDItalic, MDBoldItalic, MDStrikethrough, MDBlockquote, MDCallout,
		MDLinkText, MDWikilink, MDWikilinkBroken, MDEmbed, MDTag, MDFootnote,
		MDTableHeader, MDHTML, MDFrontMatterKey, MDFrontMatterValue, MDMath, MDEscape,
		MDCodeInfo, DiagInfo, DiagWarning, DiagError)
	add(TierDim, false, editor,
		MDHeadingMarker, MDCodeFence, MDBlockquoteMarker, MDListMarker, MDOrderedMarker,
		MDTaskUnchecked, MDTaskChecked, MDTaskCheckedText, MDLinkURL,
		MDTablePipe, MDTableDelimiter, MDHorizontalRule, MDFrontMatterFence, MDSyntaxMarker)
	add(TierBody, false, []Role{MDInlineCode, Selection}, MDInlineCode)
	add(TierBody, false, code,
		MDCodeBlock, CodeKeyword, CodeString, CodeNumber, CodeComment, CodeFunction,
		CodeType, CodeOperator, CodeVariable, CodePlain,
		CodeConstant, CodeBuiltin, CodeTag, CodeAttribute, CodeProperty, CodeEscape, CodeRegex,
		CodeInserted, CodeDeleted, CodeHeading)
	add(TierDim, false, code, CodePunctuation)

	add(TierBody, false, gutter, LineNumberActive)
	add(TierDim, false, gutter, LineNumber, GutterInfo, GutterWarning, GutterError)
	add(TierDim, true, editor, DiagSpelling, DiagGrammar, DiagInfo, DiagWarning, DiagError)
	add(TierFaint, false, []Role{EditorBG}, IndentGuide, Whitespace)
	add(TierDim, false, []Role{AppBG, EditorBG, Sidebar}, Border, BorderFocused)
	add(TierDim, false, []Role{MenuItem, PickerItem, Dialog}, Border)

	add(TierBody, false, nil,
		AppBG, EditorBG, Cursor, FindMatch, FindMatchActive, MatchingBracket, MDHighlight,
		MenuBar, MenuItem, MenuItemSelected, TabBar, TabActive, TabInactive, TabHover,
		Sidebar, SidebarItem, SidebarItemSelected, SidebarDirectory,
		StatusBar, StatusMode, StatusAccent, StatusMuted,
		Dialog, DialogTitle, Input, PickerItem, PickerItemSelected,
		Button, ButtonFocused, ButtonDanger, Tooltip,
		ToastInfo, ToastSuccess, ToastWarn, ToastError)
	add(TierDim, false, nil,
		MenuItemDisabled, MenuShortcut, InputPlaceholder, DialogBorder, ScrollbarThumb)
	add(TierFaint, false, nil, ScrollbarTrack)
	add(TierDim, false, nil, Dim)
	add(TierBody, false, []Role{EditorBG, CurrentLine, Sidebar, SidebarItemSelected, Dialog},
		GitAdded, GitModified, GitDeleted, GitUntracked, GitConflict)
	add(TierDim, false, []Role{EditorBG, CurrentLine, Sidebar, SidebarItemSelected}, GitIgnored)
	add(TierDim, true, nil, TabActive)
	add(TierBody, false, []Role{MenuItemSelected, PickerItemSelected, SidebarItemSelected}, MenuShortcut, TextMuted)
	add(TierDim, false, []Role{Dialog, MenuItem, PickerItem}, DialogBorder)
	add(TierBody, false, []Role{PickerItem, PickerItemSelected}, PickerMatch)
	add(TierDim, false, []Role{TabActive, TabInactive, TabHover}, TabModified)
	return ps
}

type ContrastIssue struct {
	Pairing Pairing
	FG, BG  Color
	Ratio   float64
	Want    float64
}

func (i ContrastIssue) String() string {
	part := "fg"
	if i.Pairing.Underline {
		part = "underline"
	}
	return fmt.Sprintf("%s %s %s on %s %s: contrast %.2f, want >= %.1f",
		i.Pairing.Role, part, i.FG, i.Pairing.On, i.BG, i.Ratio, i.Want)
}

func (t *Theme) ContrastIssues() []ContrastIssue {
	var out []ContrastIssue
	for _, p := range pairings {
		fg, bg, ok := t.pair(p)
		if !ok {
			continue
		}
		want := t.MinContrast(p.Tier)
		if ratio := Contrast(fg, bg); ratio < want {
			out = append(out, ContrastIssue{p, fg, bg, ratio, want})
		}
	}
	return out
}

func (t *Theme) pair(p Pairing) (fg, bg Color, ok bool) {
	fg = t.styles[p.Role].FG
	if p.Underline {
		fg = t.styles[p.Role].UnderlineColor
	}
	bg = t.styles[p.On].BG
	return fg, bg, fg.IsSet() && bg.IsSet()
}

func (t *Theme) enforce() {
	type key struct {
		role Role
		ul   bool
	}
	groups := map[key][]contrastReq{}
	var order []key
	for _, p := range pairings {
		if t.pinned[p.Role] {
			continue
		}
		_, bg, ok := t.pair(p)
		if !ok {
			continue
		}
		k := key{p.Role, p.Underline}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], contrastReq{bg, t.MinContrast(p.Tier)})
	}
	for _, k := range order {
		s := &t.styles[k.role]
		if k.ul {
			s.UnderlineColor = fitContrast(s.UnderlineColor, groups[k])
		} else {
			s.FG = fitContrast(s.FG, groups[k])
		}
	}
}

func (t *Theme) clone() *Theme {
	c := *t
	c.stripes = append([]Color(nil), t.stripes...)
	return &c
}
