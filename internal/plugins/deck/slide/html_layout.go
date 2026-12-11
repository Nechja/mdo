package slide

import (
	"fmt"
	"slices"
	"strings"

	"mdoffice/internal/core/theme"
)

var cssEasings = map[string]string{
	"linear":      "linear",
	"ease":        "ease",
	"ease-in":     "cubic-bezier(.55,0,1,.45)",
	"ease-out":    "cubic-bezier(.2,.7,.2,1)",
	"ease-in-out": "cubic-bezier(.65,0,.35,1)",
}

func transitionOf(st Style) string {
	t, _ := ParseTransition(st.Value(KeyTransition))
	return t.Name
}

func motionAttrs(s *Slide, st Style) string {
	var out string
	if v := strings.TrimSpace(st.Value(KeyTransition)); v != "" {
		t, _ := ParseTransition(v)
		out += fmt.Sprintf(" style=\"--dur:%dms;--ease:%s\"", t.Duration.Milliseconds(), cssEasings[t.Easing])
	}
	build := s.Build
	if build.Effect == "" {
		build, _ = ParseBuild(st.Value(KeyBuild))
	}
	if build.Effect != "" && build.Effect != "appear" {
		out += " data-build=\"" + build.Effect + "\""
	}
	return out
}

func layoutClass(l Layout) string {
	if l == LayoutAuto {
		return "content"
	}
	return l.Name()
}

func sectionClasses(s *Slide, st Style, p Palette) string {
	classes := []string{"slide", "layout-" + layoutClass(s.Layout)}
	for _, c := range st.Classes() {
		if slices.Contains([]string{"invert", "spotlight", "lead"}, c) && !slices.Contains(classes, c) {
			classes = append(classes, c)
		}
	}
	return strings.Join(append(classes, bandClasses(p.Bands)...), " ")
}

func (w *htmlWriter) slide(d *Deck, s *Slide) {
	meta, total := d.Meta, len(d.Slides)
	st := d.StyleOf(s.Index)
	p := Resolve(w.th, st)
	w.banner = ""
	if p.Bands&BandBanner != 0 {
		w.banner = w.bannerVars(p)
	}
	w.cards = bandColors(p)
	w.printf("<section class=\"%s\" id=\"slide-%d\" data-steps=\"%d\" data-transition=\"%s\"%s>\n",
		sectionClasses(s, st, p), s.Index+1, slideSteps(s), transitionOf(st), motionAttrs(s, st))
	w.bands(p)
	if header := strings.TrimSpace(st.Value(KeyHeader)); header != "" {
		w.printf("<header>%s</header>\n", esc(header))
	}
	blocks := s.Blocks
	switch s.Layout {
	case LayoutImageLeft, LayoutImageRight, LayoutBleed:
		if picture, rest, ok := ImageSplit(s.Blocks); ok {
			w.media(picture)
			blocks = rest
		}
	}
	content := "content"
	if s.Layout == LayoutBleed && len(blocks) == 0 && len(s.Footnotes) == 0 {
		content += " bare"
	}
	w.printf("<div class=\"%s\">\n", content)
	w.body(s, blocks)
	if s.Layout == LayoutTitle && s.Index == 0 && (meta.Author != "" || meta.Date != "") {
		w.printf("<p class=\"byline center\">%s</p>\n", esc(strings.TrimSpace(strings.Join(nonEmpty(meta.Author, meta.Date), " · "))))
	}
	if len(s.Footnotes) > 0 {
		w.b.WriteString("<div class=\"footnotes\">\n")
		for _, n := range s.Footnotes {
			w.printf("<p><sup>%s</sup> %s</p>\n", esc(n.Label), w.inline(n.Text))
		}
		w.b.WriteString("</div>\n")
	}
	w.b.WriteString("</div>\n")
	if s.Notes != "" {
		w.printf("<aside class=\"notes\" hidden>%s</aside>\n", esc(s.Notes))
	}
	w.b.WriteString("<footer>")
	w.printf("<span>%s</span>", esc(st.Footer(meta.Footer)))
	if st.Paginate(meta.Paginate) {
		w.printf("<span class=\"page\">%d / %d</span>", s.Index+1, total)
	}
	w.b.WriteString("</footer>\n</section>\n")
}

func (w *htmlWriter) body(s *Slide, blocks []Block) {
	switch s.Layout {
	case LayoutSplit, LayoutColumns3:
		head, cols := Columns(blocks, ColumnCount(s))
		w.blocks(head)
		class := "columns"
		if len(cols) > 2 {
			class += " many"
		}
		w.printf("<div class=\"%s\" style=\"--cols:%d\">\n", class, len(cols))
		for _, col := range cols {
			w.b.WriteString("<div class=\"column\">\n")
			w.blocks(col)
			w.b.WriteString("</div>\n")
		}
		w.b.WriteString("</div>\n")
	case LayoutStatement, LayoutNumber:
		lead, rest, ok := Statement(blocks)
		if !ok {
			w.blocks(blocks)
			return
		}
		w.b.WriteString("<div class=\"hero\">\n")
		w.block(lead)
		w.b.WriteString("</div>\n")
		w.rest(rest)
	case LayoutQuote:
		quote, attribution, rest, ok := QuoteParts(blocks)
		if !ok {
			w.blocks(blocks)
			return
		}
		w.printf("<figure class=\"pull\"%s>\n<span class=\"mark\" aria-hidden=\"true\">&#8220;</span>\n<blockquote>\n", stepAttr(quote.Step))
		for _, para := range quote.Paras {
			w.printf("<p>%s</p>\n", w.inline(para))
		}
		w.b.WriteString("</blockquote>\n")
		if len(attribution) > 0 {
			w.printf("<figcaption class=\"attribution\">%s</figcaption>\n", w.inline(attribution))
		}
		w.b.WriteString("</figure>\n")
		w.rest(rest)
	case LayoutGrid:
		w.grid(blocks)
	case LayoutSection:
		barred := false
		for _, b := range blocks {
			if !barred && b.Kind == BlockHeading {
				w.printf("<div class=\"section-bar\"%s></div>\n", stepAttr(b.Step))
				barred = true
			}
			w.block(b)
		}
	default:
		for _, b := range blocks {
			w.block(b)
			if s.Layout == LayoutTitle && b.Kind == BlockHeading && b.Level == 1 {
				w.b.WriteString("<div class=\"band\"></div>\n")
			}
		}
	}
}

func (w *htmlWriter) rest(blocks []Block) {
	if len(blocks) == 0 {
		return
	}
	w.b.WriteString("<div class=\"rest\">\n")
	w.blocks(blocks)
	w.b.WriteString("</div>\n")
}

func (w *htmlWriter) media(b Block) {
	w.printf("<div class=\"media\"%s>\n", stepAttr(b.Step))
	b.Step, b.Align = 0, AlignLeft
	w.block(b)
	w.b.WriteString("</div>\n")
}

func cardStep(card []Block) int {
	if len(card) == 0 {
		return 0
	}
	if card[0].Kind == BlockList && len(card[0].Items) > 0 {
		return card[0].Items[0].Step
	}
	return card[0].Step
}

func (w *htmlWriter) grid(blocks []Block) {
	head, cards := Cards(blocks)
	w.blocks(head)
	if len(cards) == 0 {
		return
	}
	w.printf("<div class=\"cards\" style=\"--cols:%d\">\n", GridColumns(len(cards), 200))
	for i, card := range cards {
		w.printf("<div class=\"card\" style=\"--c:%s\"%s>\n", w.cardColor(i).Hex(), stepAttr(cardStep(card)))
		w.blocks(card)
		w.b.WriteString("</div>\n")
	}
	w.b.WriteString("</div>\n")
}

func (w *htmlWriter) cardColor(i int) theme.Color {
	if len(w.cards) == 0 {
		return w.th.Accent(i)
	}
	return w.cards[i%len(w.cards)]
}

func (w *htmlWriter) heading(b Block, class, attr string) {
	level := min(max(b.Level, 1), 6)
	h := fmt.Sprintf("<h%d class=\"%s\"%s>%s</h%d>\n", level, class, attr, w.inline(b.Text), level)
	if w.banner == "" {
		w.b.WriteString(h)
		return
	}
	w.printf("<div class=\"banner\" style=\"%s\"%s>\n%s</div>\n", w.banner, attr, h)
	w.banner = ""
}
