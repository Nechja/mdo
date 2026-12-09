package deck

import (
	"slices"
	"strings"

	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

var layoutDescriptions = map[string]string{
	"default":     "headings and blocks top to bottom",
	"title":       "big block-letter title with a flag band and byline",
	"section":     "chapter divider: flag bar over a big heading",
	"center":      "everything centred",
	"split":       "two columns, <!-- column --> splits",
	"columns-3":   "three columns",
	"code":        "the code block fills the slide",
	"image-left":  "picture on the left, the rest beside it",
	"image-right": "picture on the right, the rest beside it",
	"statement":   "one huge centred sentence",
	"number":      "a huge number with a caption",
	"quote":       "large quote with its attribution",
	"bleed":       "picture fills the slide, text on a band",
	"grid":        "cards: one per ### heading or list item",
}

func layoutDescription(name string) string { return layoutDescriptions[name] }

var backgroundChoices = []struct{ value, detail string }{
	{"gradient", "soft gradient of the theme's flag stripes"},
	{"flag", "the theme's flag stripes"},
	{"accent paper", "accent fading into the page"},
	{"heading", "the heading colour"},
	{"accent", "the accent colour"},
	{"paper", "the plain page"},
	{"ink", "dark text colour, text is re-contrasted"},
}

func (p *Plugin) slideDirectiveLine(d plugin.Document, st *docState, k int, keys ...string) (int, directiveParts, bool) {
	sp := st.slides[k]
	for i := sp.First; i <= sp.Last && i < len(st.lines); i++ {
		if inFence(d, i) {
			continue
		}
		parts, ok := singleLineDirective(st.lines[i])
		if ok && parts.hasValue && slices.Contains(keys, parts.key) {
			return i, parts, true
		}
	}
	return 0, directiveParts{}, false
}

func soleDirective(line string, parts directiveParts) bool {
	rest := strings.TrimSpace(line[parts.valueEnd:])
	return rest == directiveClose
}

func (p *Plugin) setSlideDirective(d plugin.Document, key, value string, remove bool, keys ...string) {
	p.setSlideDirectiveAt(d, p.fresh(d).slideAt(d.Buffer().Cursor().Line), key, value, remove, keys...)
}

func (p *Plugin) setSlideDirectiveAt(d plugin.Document, k int, key, value string, remove bool, keys ...string) {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return
	}
	directive := "<!-- " + key + ": " + value + " -->"
	line, parts, found := p.slideDirectiveLine(d, st, k, keys...)
	var e lineEdit
	switch {
	case found && remove && soleDirective(st.lines[line], parts):
		e = lineEdit{First: line, Last: line, Lines: nil, Cursor: line}
	case found && remove:
		return
	case found:
		text := st.lines[line]
		replaced := text[:parts.keyStart] + key + text[parts.keyEnd:parts.valueStart] + value + text[parts.valueEnd:]
		e = lineEdit{First: line, Last: line, Lines: []string{replaced}, Cursor: line}
	case remove:
		p.say(d, "Slide "+itoa(k+1)+" already uses the default")
		return
	default:
		first := min(st.slides[k].First, len(st.lines)-1)
		lines := []string{directive, st.lines[first]}
		if first < st.slides[k].First {
			lines = []string{st.lines[first], directive}
		}
		e = lineEdit{First: first, Last: first, Lines: lines, Cursor: first}
	}
	cur := d.Buffer().Cursor()
	if err := d.ReplaceLines(e.First, e.Last, e.Lines); err != nil {
		p.report("Deck", err)
		return
	}
	shift := len(e.Lines) - (e.Last - e.First + 1)
	if cur.Line >= e.First && shift != 0 {
		cur.Line = max(cur.Line+shift, e.First)
	}
	cur.Line = min(cur.Line, d.Buffer().LineCount()-1)
	cur.Col = min(cur.Col, len(d.Buffer().Line(cur.Line)))
	d.Buffer().MoveTo(cur, false)
	p.h.FocusEditor()
	if remove {
		p.say(d, "Slide "+itoa(k+1)+" uses the default "+strings.TrimPrefix(key, "_"))
		return
	}
	p.say(d, "Slide "+itoa(k+1)+" "+strings.TrimPrefix(key, "_")+": "+value)
}

func (p *Plugin) currentLayout(d plugin.Document) string {
	return p.slideLayout(d, p.fresh(d).slideAt(d.Buffer().Cursor().Line))
}

func (p *Plugin) slideLayout(d plugin.Document, k int) string {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return "default"
	}
	if _, _, found := p.slideDirectiveLine(d, st, k, "layout", "_layout"); !found {
		return "default"
	}
	if s := p.parsedSlide(st, k, false); s != nil {
		return s.Layout.Name()
	}
	return "default"
}

func (p *Plugin) pickLayout(d plugin.Document) {
	current := p.currentLayout(d)
	var items []plugin.PickItem
	for _, name := range slide.LayoutNames() {
		item := plugin.PickItem{Label: name, Detail: layoutDescription(name), Current: name == current, Icon: icons.Deck, HasIcon: true, Data: name}
		if item.Current {
			item.Hint = "current"
		}
		items = append(items, item)
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Slide Layout", Placeholder: "Layout for this slide", Items: items,
		OnAccept: func(item plugin.PickItem) {
			name, _ := item.Data.(string)
			p.setSlideDirective(d, "layout", name, name == "default", "layout", "_layout")
		},
	})
}

func (p *Plugin) pickBackground(d plugin.Document) {
	var items []plugin.PickItem
	for _, c := range backgroundChoices {
		items = append(items, plugin.PickItem{Label: c.value, Detail: c.detail, Icon: icons.Deck, HasIcon: true, Data: c.value})
	}
	items = append(items, plugin.PickItem{Label: "none", Detail: "remove this slide's background", Icon: icons.Deck, HasIcon: true, Data: ""})
	p.h.Pick(plugin.PickOptions{
		Title: "Slide Background", Placeholder: "Background for this slide", Items: items,
		OnAccept: func(item plugin.PickItem) {
			value, _ := item.Data.(string)
			p.setSlideDirective(d, "_bg", value, value == "", "_bg", "_background", "_backgroundcolor", "_background-color")
		},
	})
}
