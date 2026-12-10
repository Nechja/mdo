package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

var bandChoices = []struct{ value, title string }{
	{"top", "Top"},
	{"bottom", "Bottom"},
	{"frame", "Top and Bottom"},
	{"left", "Left Edge"},
	{"right", "Right Edge"},
	{"side", "Side Panel"},
	{"diagonal", "Corner Sash"},
	{"banner", "Banner Behind the Heading"},
}

var menuTransitions = []string{"fade", "wipe", "dissolve", "slide-left", "zoom", "typewriter", "hack", "glitch", "matrix", "none"}

var bgKeys = []string{"_bg", "_background", "_backgroundcolor", "_background-color"}

var bandKeys = []string{"_band", "_bands", "_stripe", "_stripes"}

func radio(title string, checked bool, run func()) plugin.MenuItem {
	item := plugin.ActionItem(title, run)
	item.Radio = true
	item.Checked = func() bool { return checked }
	return item
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (a *author) slideMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	p := a.p
	d := ctx.Doc
	if d == nil || !d.Markdown().IsMarkdown() || ctx.Pos.Line < 0 || ctx.Pos.Line >= d.Buffer().LineCount() {
		return nil
	}
	st := p.state(d)
	if !st.clearlyDeck() || !st.onSlide(ctx.Pos.Line) || inFence(d, ctx.Pos.Line) {
		return nil
	}
	k := st.slideAt(ctx.Pos.Line)
	line := ctx.Pos.Line
	layout := p.slideLayout(d, k)
	var layouts []plugin.MenuItem
	for _, name := range slide.LayoutNames() {
		layouts = append(layouts, radio(titleCase(name), name == layout, func() {
			p.setSlideDirectiveAt(d, k, "layout", name, name == "default", "layout", "_layout")
		}))
	}
	bg := p.slideDirectiveValue(d, k, bgKeys...)
	backgrounds := []plugin.MenuItem{radio("Theme Default", bg == "", func() { p.setSlideDirectiveAt(d, k, "_bg", "", true, bgKeys...) })}
	for _, c := range backgroundChoices {
		backgrounds = append(backgrounds, radio(titleCase(c.value), strings.EqualFold(bg, c.value), func() {
			p.setSlideDirectiveAt(d, k, "_bg", c.value, false, bgKeys...)
		}))
	}
	band := p.slideDirectiveValue(d, k, bandKeys...)
	bands := []plugin.MenuItem{radio("None", band == "", func() { p.setSlideDirectiveAt(d, k, "_band", "", true, bandKeys...) })}
	for _, c := range bandChoices {
		bands = append(bands, radio(c.title, strings.EqualFold(band, c.value), func() {
			p.setSlideDirectiveAt(d, k, "_band", c.value, false, bandKeys...)
		}))
	}
	transition := strings.Fields(strings.ToLower(p.slideDirectiveValue(d, k, "_transition")))
	current := ""
	if len(transition) > 0 {
		current = transition[0]
	}
	transitions := []plugin.MenuItem{
		plugin.ActionItem("Preview Transitions…", func() { a.pickTransitionAt(d, line) }),
		plugin.Separator(),
		radio("Deck Default", current == "", func() { p.setSlideDirectiveAt(d, k, "_transition", "", true, "_transition") }),
	}
	for _, name := range menuTransitions {
		transitions = append(transitions, radio(titleCase(name), current == name, func() {
			p.setSlideDirectiveAt(d, k, "_transition", name, false, "_transition")
		}))
	}
	return []plugin.MenuItem{
		plugin.Submenu("Slide Layout", layouts...),
		plugin.Submenu("Background", backgrounds...),
		plugin.Submenu("Band", bands...),
		plugin.Submenu("Transition", transitions...),
		plugin.ActionItem("Insert Slide Element…", func() {
			d.Buffer().MoveTo(buffer.Pos{Line: line, Col: ctx.Pos.Col}, false)
			a.pickElement(d)
		}),
	}
}
