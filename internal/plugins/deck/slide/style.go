package slide

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/markdown"
)

type StyleKey uint8

const (
	KeyBackground StyleKey = iota
	KeyColor
	KeyBand
	KeyClass
	KeyTransition
	KeyHeader
	KeyFooter
	KeyPaginate
	KeyBuild
	styleKeys
)

type Style struct {
	values [styleKeys]string
	set    [styleKeys]bool
}

func (s Style) Get(k StyleKey) (string, bool) { return s.values[k], s.set[k] }

func (s Style) Value(k StyleKey) string { return s.values[k] }

func (s *Style) Set(k StyleKey, v string) {
	s.values[k], s.set[k] = v, true
}

func (s Style) Over(base Style) Style {
	for k := StyleKey(0); k < styleKeys; k++ {
		if s.set[k] {
			base.values[k], base.set[k] = s.values[k], true
		}
	}
	return base
}

func (s Style) Empty() bool {
	for _, set := range s.set {
		if set {
			return false
		}
	}
	return true
}

func (s Style) Paginate(fallback bool) bool {
	if v, ok := s.Get(KeyPaginate); ok {
		return truthy(v)
	}
	return fallback
}

func (s Style) Footer(fallback string) string {
	if v, ok := s.Get(KeyFooter); ok {
		return v
	}
	return fallback
}

func (s Style) Classes() []string { return strings.Fields(strings.ToLower(s.values[KeyClass])) }

func (s Style) HasClass(name string) bool {
	for _, c := range s.Classes() {
		if c == name {
			return true
		}
	}
	return false
}

type keyInfo struct {
	key     StyleKey
	names   []string
	values  []string
	detail  string
	freeVal bool
}

var styleVocabulary = []keyInfo{
	{KeyBackground, []string{"bg", "background", "backgroundcolor", "background-color"}, nil, "slide background: a colour, two colours for a gradient, gradient or flag", false},
	{KeyColor, []string{"color", "colour", "ink"}, nil, "text colour on the slide", false},
	{KeyBand, []string{"band", "bands", "stripe", "stripes"}, bandNames, "flag stripes: top, bottom, left, right, side, diagonal, banner, frame or none", false},
	{KeyClass, []string{"class"}, classNames, "invert, spotlight or lead", false},
	{KeyTransition, []string{"transition"}, transitionNames, "none, fade, wipe or push", false},
	{KeyHeader, []string{"header"}, nil, "text at the top of the slide", true},
	{KeyFooter, []string{"footer"}, nil, "text at the bottom of the slide", true},
	{KeyPaginate, []string{"paginate", "pagination", "page-numbers"}, []string{"true", "false"}, "show the slide number", false},
	{KeyBuild, []string{"build"}, buildNames, "items reveals list items one by one", false},
}

var (
	bandNames       = []string{"top", "bottom", "left", "right", "side", "diagonal", "banner", "frame", "none"}
	classNames      = []string{"invert", "spotlight", "lead", "none"}
	transitionNames = []string{"wipe", "fade", "push", "none"}
	buildNames      = []string{"items", "none"}
	backgroundWords = []string{"gradient", "flag"}
)

var colorNames = []string{
	"accent", "accent-2", "accent-3", "accent-4", "accent-5", "accent-6",
	"stripe-1", "stripe-2", "stripe-3", "stripe-4", "stripe-5", "stripe-6",
	"paper", "ink", "muted", "heading", "heading-2", "heading-3", "link", "code",
	"info", "success", "warning", "danger", "highlight", "black", "white",
}

func styleKeyNamed(name string) (StyleKey, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, info := range styleVocabulary {
		for _, n := range info.names {
			if n == name {
				return info.key, true
			}
		}
	}
	return 0, false
}

func vocabFor(k StyleKey) keyInfo {
	for _, info := range styleVocabulary {
		if info.key == k {
			return info
		}
	}
	return keyInfo{}
}

func parseStyleDirective(key, value string) (k StyleKey, spot, ok bool) {
	key = strings.TrimSpace(key)
	spot = strings.HasPrefix(key, "_")
	k, ok = styleKeyNamed(strings.TrimPrefix(key, "_"))
	return k, spot, ok
}

func (s *Style) apply(key, value string) bool {
	k, _, ok := parseStyleDirective(key, value)
	if !ok {
		return false
	}
	s.Set(k, strings.TrimSpace(unquote(strings.TrimSpace(value))))
	return true
}

func styleProblem(k StyleKey, value string) string {
	value = strings.TrimSpace(unquote(strings.TrimSpace(value)))
	switch k {
	case KeyBackground:
		return backgroundProblem(value)
	case KeyColor:
		if value != "" && !ColorSyntax(value) {
			return "unknown colour " + strconv.Quote(value) + ", use a theme colour like accent, stripe-2 or a hex like #1e66f5"
		}
	case KeyBand:
		for _, w := range words(value) {
			if !contains(bandNames, w) && !ColorSyntax(w) {
				return "unknown band " + strconv.Quote(w) + suggestion(w, bandNames) + ", use top, bottom, left, right, side, diagonal, banner, frame or none"
			}
		}
	case KeyClass:
		for _, w := range words(value) {
			if !contains(classNames, w) {
				return "unknown class " + strconv.Quote(w) + suggestion(w, classNames) + ", use invert, spotlight or lead"
			}
		}
	case KeyTransition:
		if !contains(transitionNames, strings.ToLower(value)) {
			return "unknown transition " + strconv.Quote(value) + suggestion(value, transitionNames) + ", use wipe, fade, push or none"
		}
	case KeyBuild:
		if !contains(buildNames, strings.ToLower(value)) {
			return "unknown build " + strconv.Quote(value) + suggestion(value, buildNames) + ", use items or none"
		}
	case KeyPaginate:
		switch strings.ToLower(value) {
		case "true", "false", "yes", "no", "on", "off", "1", "0":
		default:
			return "paginate is true or false"
		}
	}
	return ""
}

func backgroundProblem(value string) string {
	ws := words(value)
	if len(ws) == 0 {
		return ""
	}
	if len(ws) == 1 && contains(backgroundWords, ws[0]) {
		return ""
	}
	for _, w := range ws {
		if !ColorSyntax(w) {
			return "unknown colour " + strconv.Quote(w) + suggestion(w, append(append([]string(nil), colorNames...), backgroundWords...)) + ", use a theme colour like accent or stripe-2, a hex like #1e66f5, gradient or flag"
		}
	}
	return ""
}

func words(v string) []string {
	return strings.Fields(strings.ToLower(strings.NewReplacer(",", " ", "+", " ").Replace(v)))
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func suggestion(v string, options []string) string {
	if best, ok := Nearest(v, options); ok {
		return ", did you mean " + best + "?"
	}
	return ""
}

func Nearest(v string, options []string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	best, bestD := "", 3
	for _, o := range options {
		d := editDistance(v, o)
		if strings.HasPrefix(o, v) && len(v) >= 2 {
			d = min(d, 1)
		}
		if d < bestD {
			best, bestD = o, d
		}
	}
	return best, best != "" && bestD <= min(2, max(1, len(v)/2))
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func ColorSyntax(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) != 3 && len(h) != 6 {
			return false
		}
		_, err := strconv.ParseUint(h, 16, 32)
		return err == nil
	}
	if contains(colorNames, v) {
		return true
	}
	for _, prefix := range []string{"stripe-", "accent-"} {
		if rest, ok := strings.CutPrefix(v, prefix); ok {
			n, err := strconv.Atoi(rest)
			return err == nil && n >= 1 && n <= 12
		}
	}
	switch v {
	case "fg", "text", "bg", "background", "foreground", "heading-1", "h1", "h2", "h3", "tip", "note", "error", "caution", "important":
		return true
	}
	return false
}

type DirectiveName struct {
	Name   string
	Detail string
}

func DirectiveNames() []DirectiveName {
	out := []DirectiveName{
		{"layout", "slide layout: title, section, columns, statement, quote, grid…"},
		{"align", "left, center or right for the blocks below"},
		{"pause", "reveal what follows on the next step"},
		{"column", "start the next column"},
		{"notes", "speaker notes"},
	}
	for _, info := range styleVocabulary {
		out = append(out, DirectiveName{info.names[0], info.detail})
		out = append(out, DirectiveName{"_" + info.names[0], info.detail + " (this slide only)"})
	}
	return out
}

func DirectiveValues(key string) []string {
	key = strings.ToLower(strings.TrimSpace(key))
	switch key {
	case "layout":
		return append([]string(nil), layoutNames...)
	case "align":
		return []string{"left", "center", "right"}
	}
	k, _, ok := parseStyleDirective(key, "")
	if !ok {
		return nil
	}
	switch k {
	case KeyBackground:
		return append(append([]string(nil), colorNames...), backgroundWords...)
	case KeyColor:
		return append([]string(nil), colorNames...)
	case KeyBand:
		return append([]string(nil), bandNames...)
	}
	return append([]string(nil), vocabFor(k).values...)
}

func DeckKeys() []DirectiveName {
	out := []DirectiveName{
		{"theme", "any theme id, e.g. rainbow or cyberpunk-tokyo"},
		{"align", "left, center or right"},
		{"author", "shown on the title slide"},
		{"date", "shown on the title slide"},
		{"title", "deck title"},
	}
	for _, info := range styleVocabulary {
		out = append(out, DirectiveName{info.names[0], info.detail})
	}
	return out
}

func StyleCascade(lines []string, spans []markdown.Slide, meta Meta) []Style {
	out := make([]Style, len(spans))
	cur := meta.Style
	for i, sp := range spans {
		fenced := false
		for _, line := range Body(lines, sp) {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				fenced = !fenced
				continue
			}
			if fenced || !strings.HasPrefix(t, "<!--") || !strings.HasSuffix(t, "-->") {
				continue
			}
			inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, "<!--"), "-->"))
			for _, part := range directiveLines(inner) {
				key, value, ok := strings.Cut(part, ":")
				if !ok || strings.HasPrefix(strings.TrimSpace(key), "_") {
					continue
				}
				cur.apply(key, value)
			}
		}
		out[i] = cur
	}
	return out
}

func directiveLines(inner string) []string {
	var out []string
	for _, part := range strings.Split(inner, "\n") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
