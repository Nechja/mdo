package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

type deckStyle struct {
	name       string
	detail     string
	theme      string
	bg         string
	band       string
	transition string
	look       string
}

var deckStyles = []deckStyle{
	{name: "Keynote Clean", detail: "white page, no stripes, a soft dissolve", theme: "paper", bg: "paper", band: "none", transition: "dissolve 500ms ease-in-out"},
	{name: "Keynote Night", detail: "dark and quiet, a slow fade", theme: "midnight", bg: "paper", band: "none", transition: "fade 500ms ease-in-out"},
	{name: "Editorial", detail: "warm paper, a thin rule on top, fades", theme: "solarized", bg: "paper", band: "top", transition: "fade 600ms ease-in-out"},
	{name: "Neon", detail: "electric colours framed in light, zooms", theme: "cyberpunk-tokyo", bg: "gradient", band: "frame", transition: "zoom 350ms ease-out"},
	{name: "Terminal", detail: "high contrast, text types itself in", theme: "high-contrast", bg: "paper", band: "none", transition: "typewriter"},
	{name: "Pride", detail: "rainbow gradient with flag stripes, wipes", theme: "rainbow", bg: "gradient", band: "frame", transition: "wipe"},
	{name: "Cosy", detail: "café colours, a band at the bottom, fades", theme: "cat-cafe", bg: "accent paper", band: "bottom", transition: "fade"},
	{name: "Geocities", detail: "loud flag background, a corner sash, slides", theme: "geocities", bg: "flag", band: "diagonal", transition: "slide-left"},
	{name: "Zerocool", detail: "hacker green on black, slides decrypt in", look: "zerocool", transition: "hack"},
	{name: "Plain", detail: "remove the deck style: your theme, no extras"},
}

type metaValue struct {
	key, value string
}

func (s deckStyle) values() []metaValue {
	look := s.look
	if look == "default" {
		look = ""
	}
	return []metaValue{{"theme", s.theme}, {"style", look}, {"bg", s.bg}, {"band", s.band}, {"transition", s.transition}}
}

func (s deckStyle) preview(current *theme.Theme) stagePreview {
	sp := stagePreview{Theme: s.theme, Look: s.look, Transition: s.transition}
	if sp.Theme == "" && current != nil {
		sp.Theme = current.ID
	}
	if sp.Look == "" {
		sp.Look = "default"
	}
	bg, band := s.bg, s.band
	if bg == "" {
		bg = "paper"
	}
	if band == "" {
		band = "none"
	}
	sp.Style.Set(slide.KeyBackground, bg)
	sp.Style.Set(slide.KeyBand, band)
	if s.transition != "" {
		sp.Style.Set(slide.KeyTransition, s.transition)
	}
	return sp
}

func frontMatterEnd(lines []string) (int, bool) {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return 0, false
	}
	for i := 1; i < len(lines); i++ {
		switch strings.TrimSpace(lines[i]) {
		case "---", "...":
			return i, true
		}
	}
	return 0, false
}

func indented(line string) bool { return line != "" && (line[0] == ' ' || line[0] == '\t') }

func metaKey(line string) string {
	key, _, ok := strings.Cut(strings.TrimSpace(line), ":")
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(key))
}

func metaLine(indent, key, value string) string { return indent + key + ": " + value }

func deckMetaEdit(lines []string, values []metaValue) lineEdit {
	end, ok := frontMatterEnd(lines)
	if !ok {
		var block []string
		for _, v := range values {
			if v.value != "" {
				block = append(block, metaLine("  ", v.key, v.value))
			}
		}
		out := []string{"---"}
		if len(block) > 0 {
			out = append(append(out, "deck:"), block...)
		}
		out = append(out, "---")
		if len(lines) > 0 {
			out = append(out, lines[0])
		}
		return lineEdit{First: 0, Last: 0, Lines: out}
	}
	deckAt := -1
	for i := 1; i < end; i++ {
		if !indented(lines[i]) && metaKey(lines[i]) == "deck" {
			deckAt = i
			break
		}
	}
	if deckAt < 0 {
		var block []string
		for _, v := range values {
			if v.value != "" {
				block = append(block, metaLine("  ", v.key, v.value))
			}
		}
		if len(block) == 0 {
			return lineEdit{First: end, Last: end, Lines: []string{lines[end]}}
		}
		out := append(append([]string{"deck:"}, block...), lines[end])
		return lineEdit{First: end, Last: end, Lines: out}
	}
	last := deckAt
	indent := "  "
	found := false
	for i := deckAt + 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		if !indented(lines[i]) {
			break
		}
		last = i
		if !found {
			t := strings.TrimLeft(lines[i], " \t")
			indent, found = lines[i][:len(lines[i])-len(t)], true
		}
	}
	body := append([]string(nil), lines[deckAt+1:last+1]...)
	for _, v := range values {
		at := -1
		for i, l := range body {
			if indented(l) && len(l)-len(strings.TrimLeft(l, " \t")) == len(indent) && metaKey(l) == v.key {
				at = i
				break
			}
		}
		switch {
		case at >= 0 && v.value == "":
			body = append(body[:at], body[at+1:]...)
		case at >= 0:
			body[at] = metaLine(indent, v.key, v.value)
		case v.value != "":
			body = append(body, metaLine(indent, v.key, v.value))
		}
	}
	return lineEdit{First: deckAt, Last: last, Lines: append([]string{lines[deckAt]}, body...)}
}

func (p *Plugin) currentDeckStyle(st *docState) string {
	meta := st.meta
	look := strings.ToLower(strings.TrimSpace(meta.Look))
	name := strings.ToLower(strings.TrimSpace(meta.Theme))
	for _, s := range deckStyles {
		if s.look == "zerocool" && look == "zerocool" {
			return s.name
		}
		if s.theme != "" && s.look == "" && look != "zerocool" && (name == s.theme || strings.TrimSuffix(strings.TrimSuffix(name, "-dark"), "-light") == s.theme) && meta.Style.Value(slide.KeyBand) == s.band {
			return s.name
		}
	}
	if name == "" && look == "" && !st.meta.Deck {
		return "Plain"
	}
	return ""
}

func (a *author) pickDeckStyle(d plugin.Document) {
	p := a.p
	st := p.fresh(d)
	current := p.currentDeckStyle(st)
	editorTheme := p.h.Theme()
	var items []plugin.PickItem
	for _, s := range deckStyles {
		item := plugin.PickItem{Label: s.name, Detail: s.detail, Icon: icons.Deck, HasIcon: true, Data: s, Current: s.name == current}
		if s.theme != "" {
			item.Hint = s.theme
		} else if s.look != "" {
			item.Hint = "style: " + s.look
		}
		items = append(items, item)
	}
	lp := p.openLivePreview(d)
	p.h.Pick(plugin.PickOptions{
		Title: "Deck Style", Placeholder: "A look for the whole deck", Items: items,
		OnHighlight: func(item plugin.PickItem) {
			s, _ := item.Data.(deckStyle)
			lp.show(s.preview(editorTheme))
		},
		OnAccept: func(item plugin.PickItem) {
			s, _ := item.Data.(deckStyle)
			lp.close()
			a.applyDeckStyle(d, s)
		},
		OnCancel: lp.close,
	})
}

func (a *author) applyDeckStyle(d plugin.Document, s deckStyle) {
	p := a.p
	st := p.fresh(d)
	e := deckMetaEdit(st.lines, s.values())
	b := d.Buffer()
	cur := b.Cursor()
	if err := d.ReplaceLines(e.First, e.Last, e.Lines); err != nil {
		p.report("Deck", err)
		return
	}
	if cur.Line > e.Last || cur.Line >= e.First && e.First == 0 && len(e.Lines) > 1 {
		cur.Line += len(e.Lines) - (e.Last - e.First + 1)
	}
	cur.Line = min(max(cur.Line, 0), b.LineCount()-1)
	cur.Col = min(cur.Col, len(b.Line(cur.Line)))
	b.MoveTo(cur, false)
	p.h.RevealPosition(d, buffer.Pos{Line: cur.Line, Col: cur.Col})
	p.h.FocusEditor()
	p.say(d, "Deck style: "+s.name)
}
