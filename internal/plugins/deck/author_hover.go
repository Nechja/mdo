package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

var layoutSketches = map[string][]string{
	"default":     {"HHHHHH        ", "TTTTTTTTTTT   ", "TTTTTTTT      ", "              "},
	"title":       {"              ", "  HHHHHHHHHH  ", "  SSSSSSSSSS  ", "    TTTTTT    "},
	"section":     {"              ", "SSSS          ", "HHHHHHHHH     ", "TTTTTT        "},
	"center":      {"              ", "    HHHHHH    ", "   TTTTTTTT   ", "              "},
	"split":       {"HHHHHH        ", "TTTTTT TTTTTT ", "TTTTT  TTTTT  ", "TTTTTT TTTT   "},
	"columns-3":   {"HHHHHH        ", "TTTT TTTT TTTT", "TTT  TTTT TTT ", "TTTT TTT  TTTT"},
	"code":        {"HHHHHH        ", "CCCCCCCCCCCCCC", "CCCCCCCCCCCCCC", "CCCCCCCCCCCCCC"},
	"image-left":  {"PPPPPP HHHHHH ", "PPPPPP TTTTTT ", "PPPPPP TTTTT  ", "PPPPPP        "},
	"image-right": {"HHHHHH  PPPPPP", "TTTTTT  PPPPPP", "TTTTT   PPPPPP", "        PPPPPP"},
	"statement":   {"              ", " HHHHHHHHHHHH ", "    TTTTTT    ", "              "},
	"number":      {"              ", "    NNNNNN    ", "   TTTTTTTT   ", "              "},
	"quote":       {"Q             ", "  HHHHHHHHHH  ", "  HHHHHHH     ", "       TTTTTT "},
	"bleed":       {"PPPPPPPPPPPPPP", "PPPPPPPPPPPPPP", "PPPPPPPPPPPPPP", "TTTTTTTTTTTTTT"},
	"grid":        {"HHHHHH        ", "BBBB BBBB BBBB", "BBBB BBBB BBBB", "              "},
}

func bandSketch(words []string) []string {
	rows := []string{"HHHHHH        ", "TTTTTTTTTTT   ", "TTTTTTTT      ", "              "}
	grid := make([][]byte, len(rows))
	for i, r := range rows {
		grid[i] = []byte(r)
	}
	last := len(grid) - 1
	width := len(grid[0])
	for _, w := range words {
		switch w {
		case "top":
			copy(grid[0], strings.Repeat("S", width))
		case "bottom":
			copy(grid[last], strings.Repeat("S", width))
		case "frame":
			copy(grid[0], strings.Repeat("S", width))
			copy(grid[last], strings.Repeat("S", width))
		case "left":
			for _, r := range grid {
				r[0] = 'V'
			}
		case "right":
			for _, r := range grid {
				r[width-1] = 'V'
			}
		case "side":
			for _, r := range grid {
				copy(r, "VVVV")
			}
		case "diagonal":
			for i, r := range grid {
				for x := width - 1 - i*2; x >= 0 && x >= width-4-i*2; x-- {
					r[x] = 'S'
				}
			}
		case "banner":
			copy(grid[0], strings.Repeat("B", width))
		}
	}
	out := make([]string, len(grid))
	for i, r := range grid {
		out[i] = string(r)
	}
	return out
}

func backgroundSketch(value string) []string {
	words := strings.Fields(strings.ToLower(value))
	if len(words) == 0 {
		return nil
	}
	switch {
	case words[0] == "gradient", words[0] == "flag", len(words) > 1:
		return []string{"GGGGGGGGGGGGGG", "gggggggggggggg", "GGGGGGGGGGGGGG", "gggggggggggggg"}
	}
	return nil
}

type sketchInk struct {
	block, plain string
	role         theme.Role
	attr         draw.Attr
}

var sketchInks = map[byte]sketchInk{
	'H': {"━", "=", theme.MDHeading1, draw.Bold},
	'T': {"─", "-", theme.TextMuted, 0},
	'P': {"▓", "#", theme.MDHeading2, 0},
	'C': {"░", ":", theme.MDCodeBlock, 0},
	'N': {"█", "#", theme.MDHeading1, 0},
	'Q': {"“", "\"", theme.MDHeading1, draw.Bold},
	'B': {"▄", "+", theme.MDHeading3, 0},
	'G': {"▀", "~", theme.MDHeading2, 0},
	'g': {"▄", "~", theme.MDHeading4, 0},
}

var stripeRoles = []theme.Role{theme.MDHeading1, theme.MDHeading2, theme.MDHeading3, theme.MDHeading4, theme.MDHeading5, theme.MDHeading6}

func sketchCell(c byte, x, y int, blocks bool) plugin.HoverSpan {
	var ink sketchInk
	switch c {
	case 'S':
		ink = sketchInk{"▀", "=", stripeRoles[x%len(stripeRoles)], 0}
	case 'V':
		ink = sketchInk{"▌", "|", stripeRoles[y%len(stripeRoles)], 0}
	default:
		known := false
		ink, known = sketchInks[c]
		if !known {
			return plugin.HoverSpan{Text: " "}
		}
	}
	text := ink.block
	if !blocks {
		text = ink.plain
	}
	return plugin.HoverSpan{Text: text, Role: ink.role, HasRole: true, Attr: ink.attr}
}

func renderSketch(rows []string, blocks bool) []plugin.HoverLine {
	if len(rows) == 0 {
		return nil
	}
	horizontal, vertical, corners := "─", "│", [4]string{"┌", "┐", "└", "┘"}
	if !blocks {
		horizontal, vertical, corners = "-", "|", [4]string{"+", "+", "+", "+"}
	}
	frame := func(text string) plugin.HoverSpan {
		return plugin.HoverSpan{Text: text, Role: theme.Border, HasRole: true}
	}
	width := len(rows[0])
	out := []plugin.HoverLine{{frame(corners[0] + strings.Repeat(horizontal, width) + corners[1])}}
	for y, r := range rows {
		line := plugin.HoverLine{frame(vertical)}
		for x := 0; x < len(r); x++ {
			line = append(line, sketchCell(r[x], x, y, blocks))
		}
		out = append(out, append(line, frame(vertical)))
	}
	return append(out, plugin.HoverLine{frame(corners[2] + strings.Repeat(horizontal, width) + corners[3])})
}

type directiveHelp struct {
	title  string
	lines  []string
	sketch []string
}

func keyDetail(key string) string {
	bare := strings.TrimPrefix(key, "_")
	for _, n := range slide.DirectiveNames() {
		if n.Name == bare {
			return n.Detail
		}
	}
	for _, n := range slide.DeckKeys() {
		if n.Name == bare {
			return n.Detail
		}
	}
	k, ok := canonicalKey(bare)
	if ok {
		return keyDetail(k)
	}
	return ""
}

func canonicalKey(key string) (string, bool) {
	switch key {
	case "background", "backgroundcolor", "background-color":
		return "bg", true
	case "colour", "ink":
		return "color", true
	case "bands", "stripe", "stripes":
		return "band", true
	case "step":
		return "pause", true
	case "col":
		return "column", true
	case "note", "speaker":
		return "notes", true
	case "look":
		return "style", true
	}
	return key, false
}

func explainDirective(key, value string, deckWide bool) directiveHelp {
	bare := strings.TrimPrefix(key, "_")
	canon, _ := canonicalKey(bare)
	value = strings.TrimSpace(value)
	h := directiveHelp{title: key}
	if value != "" {
		h.title += ": " + value
	}
	if d := keyDetail(bare); d != "" && (canon != "layout" || layoutDescription(strings.ToLower(value)) == "") {
		h.lines = append(h.lines, strings.ToUpper(d[:1])+d[1:])
	}
	switch {
	case deckWide:
		h.lines = append(h.lines, "Deck-wide: every slide uses it unless a slide says otherwise.")
	case strings.HasPrefix(key, "_"):
		h.lines = append(h.lines, "The _ makes it apply to this slide only.")
	case canon != "layout" && canon != "align" && canon != "pause" && canon != "column" && canon != "notes":
		h.lines = append(h.lines, "Sticky: this slide and every slide after it. Write _"+bare+" for this slide only.")
	}
	words := strings.Fields(strings.ToLower(value))
	switch canon {
	case "layout":
		if desc := layoutDescription(strings.ToLower(value)); desc != "" {
			h.lines = append(h.lines, "Layout: "+desc)
		}
		h.sketch = layoutSketches[strings.ToLower(value)]
	case "band":
		h.sketch = bandSketch(words)
	case "bg":
		h.sketch = backgroundSketch(value)
	case "transition":
		if len(words) > 0 {
			name, _ := slide.ParseTransition(value)
			if desc := transitionDescription(name.Name); desc != "" {
				h.lines = append(h.lines, name.Name+": "+desc)
			}
			h.lines = append(h.lines, "Timing: "+transitionSummary(value))
		}
		h.lines = append(h.lines, "Slide Transition… previews each one live.")
	case "build":
		b, problem := slide.ParseBuild(value)
		switch {
		case problem != "":
			h.lines = append(h.lines, problem)
		case b.Items && b.Effect != "":
			h.lines = append(h.lines, "Each list item arrives on its own step with "+b.Effect+".")
		case b.Items:
			h.lines = append(h.lines, "Each list item arrives on its own step. Add appear, fade or slide for an effect.")
		}
	case "style":
		if strings.EqualFold(value, "zerocool") {
			h.lines = append(h.lines, "Hacker green on black. Pair it with hack, glitch or matrix transitions.")
		}
		h.lines = append(h.lines, "Deck Style… previews whole-deck looks.")
	case "theme":
		h.lines = append(h.lines, "A theme stem like rainbow follows your light or dark choice.")
	}
	return h
}

func (p *Plugin) directiveHover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	if p.h.CompletionVisible() {
		return plugin.Hover{}, false
	}
	b := d.Buffer()
	if pos.Line < 0 || pos.Line >= b.LineCount() {
		return plugin.Hover{}, false
	}
	text := b.Line(pos.Line)
	if !strings.Contains(text, ":") && !strings.Contains(text, directiveOpen) || !d.Markdown().IsMarkdown() {
		return plugin.Hover{}, false
	}
	st := p.state(d)
	if !st.clearlyDeck() || inFence(d, pos.Line) {
		return plugin.Hover{}, false
	}
	var parts directiveParts
	deckWide := false
	switch {
	case st.onSlide(pos.Line):
		var ok bool
		if parts, ok = p.directiveAt(d, pos.Line); !ok || !knownDirective(parts.key) {
			return plugin.Hover{}, false
		}
	case st.meta.Deck && indented(text) && underDeck(b.Line, pos.Line):
		var ok bool
		if parts, ok = splitDirective(text, 0); !ok || !parts.hasValue {
			return plugin.Hover{}, false
		}
		deckWide = true
	default:
		return plugin.Hover{}, false
	}
	start := parts.keyStart
	if open := strings.Index(text, directiveOpen); open >= 0 && open < start {
		start = open
	}
	end := max(parts.valueEnd, parts.keyEnd)
	if shut := strings.Index(text[end:], directiveClose); shut >= 0 {
		end += shut + len(directiveClose)
	}
	if pos.Col < start || pos.Col > end {
		return plugin.Hover{}, false
	}
	value := ""
	if parts.hasValue {
		value = text[parts.valueStart:parts.valueEnd]
	}
	if notesDirective(parts.key) {
		value = ""
	}
	help := explainDirective(parts.key, value, deckWide)
	blocks := slide.GlyphsFor(p.h.Icons()).Blocks
	hover := plugin.Hover{Range: buffer.Range{Start: buffer.Pos{Line: pos.Line, Col: start}, End: buffer.Pos{Line: pos.Line, Col: end}}, Title: help.title}
	for _, l := range help.lines {
		hover.Rich = append(hover.Rich, plugin.HoverLine{{Text: l}})
	}
	if sketch := renderSketch(help.sketch, blocks); len(sketch) > 0 {
		hover.Rich = append(hover.Rich, plugin.HoverLine{{Text: " "}})
		hover.Rich = append(hover.Rich, sketch...)
	}
	return hover, true
}
