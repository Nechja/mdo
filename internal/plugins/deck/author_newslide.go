package deck

import (
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type slideTemplate struct {
	name, detail, text string
}

var slideTemplates = []slideTemplate{
	{"Title", "big block-letter title, subtitle and your name", "<!-- layout: title -->\n# ${Presentation title}\n\n## ${A subtitle worth reading}\n\n${Your name}"},
	{"Section", "a chapter divider", "<!-- layout: section -->\n# ${Part one}\n\n## ${What this part covers}"},
	{"Title and bullets", "a heading and a list", "## ${Heading}\n\n- ${First point}\n- ${Second point}\n- ${Third point}"},
	{"Two columns", "a heading over two columns", "<!-- layout: split -->\n## ${Two sides}\n\n- ${One point}\n- ${Another point}\n\n<!-- column -->\n\n- ${A counterpoint}\n- ${And another}"},
	{"Image and text", "a picture beside a few words", "<!-- layout: image-left -->\n## ${Heading}\n\n${What the picture shows.}\n\n![${Describe the picture}](${picture.png})"},
	{"Statement", "one sentence on a soft gradient", "<!-- layout: statement -->\n<!-- _bg: gradient -->\n${One sentence worth remembering.}\n\n${A quieter line underneath.}"},
	{"Big number", "a huge figure and its caption", "<!-- layout: number -->\n# ${42%}\n\n${of what, and why it matters}"},
	{"Quote", "a large quote and who said it", "<!-- layout: quote -->\n> ${Simplicity is prerequisite for reliability.}\n\n— ${Edsger W. Dijkstra}"},
	{"Agenda", "a numbered list revealed step by step", "<!-- _build: items fade -->\n## ${Agenda}\n\n1. ${Where we are}\n2. ${Where we are going}\n3. ${How we get there}"},
	{"Cards", "three cards in a grid", "<!-- layout: grid -->\n## ${Three things}\n\n### ${First}\n\n${Why it matters}\n\n### ${Second}\n\n${Why it matters}\n\n### ${Third}\n\n${Why it matters}"},
	{"Code", "code that steps through its lines", "<!-- layout: code -->\n## ${How it works}\n\n```go {1|2-3}\nfunc main() {\n\t${println(\"hello\")}\n}\n```"},
	{"Thank you", "a closing slide", "<!-- layout: center -->\n<!-- _bg: gradient -->\n# ${Thank you}\n\n${questions@example.com}"},
}

func (a *author) pickNewSlide(d plugin.Document) {
	p := a.p
	target, ok := p.targetSlide(d, d.Buffer().Cursor().Line)
	if !ok {
		return
	}
	var items []plugin.PickItem
	for _, t := range slideTemplates {
		items = append(items, plugin.PickItem{Label: t.name, Detail: t.detail, Icon: icons.Deck, HasIcon: true, Data: t})
	}
	lp := p.openLivePreview(d)
	p.h.Pick(plugin.PickOptions{
		Title: "New Slide from Layout", Placeholder: "Add a slide after slide " + itoa(target.k+1), Items: items,
		OnHighlight: func(item plugin.PickItem) {
			t, _ := item.Data.(slideTemplate)
			lp.show(stagePreview{Body: stripSnippet(t.text), HasBody: true})
		},
		OnAccept: func(item plugin.PickItem) {
			t, _ := item.Data.(slideTemplate)
			lp.close()
			a.insertSlide(d, t)
		},
		OnCancel: lp.close,
	})
}

func (a *author) insertSlide(d plugin.Document, t slideTemplate) {
	p := a.p
	st := p.fresh(d)
	k := st.slideAt(d.Buffer().Cursor().Line)
	if !p.validSlide(st, k) {
		return
	}
	lines, marks := expandSnippet(t.text)
	e := appendAfter(st.lines, st.slides[k], lines)
	if err := d.ReplaceLines(e.First, e.Last, e.Lines); err != nil {
		p.report("Deck", err)
		return
	}
	p.h.FocusEditor()
	a.snip.begin(d, e.Cursor, lines, marks)
	message := "Added slide " + itoa(k+2) + ": " + t.name
	if len(marks) > 1 {
		message += ", Tab moves to the next field"
	}
	p.say(d, message)
}
