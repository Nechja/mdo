package deck

import (
	"slices"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

type element struct {
	label      string
	detail     string
	section    string
	directives []string
	text       string
	lead       bool
	transition string
	more       bool
}

const (
	imageCommand     = "images.insert"
	imageCommandHint = "or Insert Image from File…"
)

var pixelsHeart = "```pixels\n" +
	"size: 11x9\n" +
	"palette:\n" +
	"  .: transparent\n" +
	"  r: #E40303 red\n" +
	"  w: #FFFFFF white\n" +
	"---\n" +
	"..rr...rr..\n" +
	".rrrr.rrrr.\n" +
	"rrwrrrrrrrr\n" +
	"rwrrrrrrrrr\n" +
	"rrrrrrrrrrr\n" +
	".rrrrrrrrr.\n" +
	"..rrrrrrr..\n" +
	"...rrrrr...\n" +
	".....r.....\n" +
	"```"

var slideElements = []element{
	{label: "Colour band", detail: "flag stripes along the top and bottom", section: "Colour", directives: []string{"_band: frame"}},
	{label: "Banner", detail: "a solid bar behind the slide's heading", section: "Colour", directives: []string{"_band: banner"}},
	{label: "Side panel", detail: "a wide panel of stripes on the left", section: "Colour", directives: []string{"_band: side"}},
	{label: "Gradient background", detail: "a soft gradient of the theme's colours", section: "Colour", directives: []string{"_bg: gradient"}},
	{label: "Flag background", detail: "the theme's stripes behind the slide", section: "Colour", directives: []string{"_bg: flag"}},
	{label: "Image left", detail: "picture on the left, text beside it; " + imageCommandHint, section: "Pictures", directives: []string{"layout: image-left"}, text: "![${Describe the picture}](${picture.png})"},
	{label: "Image right", detail: "picture on the right, text beside it", section: "Pictures", directives: []string{"layout: image-right"}, text: "![${Describe the picture}](${picture.png})"},
	{label: "Full-bleed image", detail: "the picture fills the slide, text on a band", section: "Pictures", directives: []string{"layout: bleed"}, text: "![${Describe the picture}](${picture.png})"},
	{label: "Pixels drawing", detail: "a pixel-art heart to edit in Pixels", section: "Pictures", text: pixelsHeart},
	{label: "Two columns", detail: "side by side, <!-- column --> splits them", section: "Layout", directives: []string{"layout: split"}, text: "${Left side}\n\n<!-- column -->\n\n${Right side}"},
	{label: "Three columns", detail: "three headed columns", section: "Layout", directives: []string{"layout: columns-3"}, text: "### ${First}\n\n${Why it matters}\n\n<!-- column -->\n\n### ${Second}\n\n${Why it matters}\n\n<!-- column -->\n\n### ${Third}\n\n${Why it matters}"},
	{label: "Comparison", detail: "before and after in two columns", section: "Layout", directives: []string{"layout: split"}, text: "### ${Before}\n\n- ${Slow}\n- ${Manual}\n\n<!-- column -->\n\n### ${After}\n\n- ${Fast}\n- ${Automatic}"},
	{label: "Cards", detail: "a grid with one card per ### heading", section: "Layout", directives: []string{"layout: grid"}, text: "### ${Write}\n\n${Notes and documents}\n\n### ${Present}\n\n${Slides from the same file}\n\n### ${Share}\n\n${HTML and PDF}"},
	{label: "Big number", detail: "one huge figure with a caption", section: "Text", directives: []string{"layout: number"}, text: "# ${42%}\n\n${of what, and why it matters}", lead: true},
	{label: "Statement", detail: "one sentence, huge and centred", section: "Text", directives: []string{"layout: statement"}, text: "${One sentence worth remembering.}", lead: true},
	{label: "Quote", detail: "a large quote with its attribution", section: "Text", directives: []string{"layout: quote"}, text: "> ${Simplicity is prerequisite for reliability.}\n\n— ${Edsger W. Dijkstra}"},
	{label: "Callout: info", detail: "a tinted note panel", section: "Text", text: "> [!NOTE]\n> ${Something worth knowing.}"},
	{label: "Callout: tip", detail: "a tinted tip panel", section: "Text", text: "> [!TIP]\n> ${A better way to do it.}"},
	{label: "Callout: warning", detail: "a tinted warning panel", section: "Text", text: "> [!WARNING]\n> ${Needs your attention.}"},
	{label: "Checklist", detail: "done, doing, next", section: "Text", text: "- [x] ${Done}\n- [ ] ${Doing}\n- [ ] ${Next}"},
	{label: "Timeline", detail: "milestones across a table", section: "Data", text: "| ${2025} | ${2026} | ${2027} |\n|:---:|:---:|:---:|\n| ${Idea} | ${Build} | ${Ship} |"},
	{label: "Progress bar", detail: "a labelled bar drawn with blocks", section: "Data", text: "**${Launch readiness}** `███████░░░` ${70%}"},
	{label: "Code with highlighted lines", detail: "{2|3} steps through the lines", section: "Data", text: "```${go} {${2|3}}\nfunc main() {\n\t${println(\"step one\")}\n\t${println(\"step two\")}\n}\n```"},
	{label: "Diagram: flowchart", detail: "boxes and arrows, drawn on the slide", section: "Diagrams", text: "```mermaid\nflowchart LR\n  A[${Idea}] --> B[${Build}] --> C[${Ship}]\n```"},
	{label: "Diagram: sequence", detail: "who says what to whom", section: "Diagrams", text: "```mermaid\nsequenceDiagram\n  participant A as ${Alice}\n  participant B as ${Bob}\n  A->>B: ${Hello}\n  B-->>A: ${Hi}\n```"},
	{label: "Diagram: timeline", detail: "periods and their events", section: "Diagrams", text: "```mermaid\ntimeline\n  title ${Our year}\n  ${Spring} : ${Idea}\n  ${Summer} : ${Build}\n  ${Autumn} : ${Ship}\n```"},
	{label: "Diagram: mindmap", detail: "a topic and its branches", section: "Diagrams", text: "```mermaid\nmindmap\n  root((${Topic}))\n    ${First idea}\n    ${Second idea}\n    ${Third idea}\n```"},
	{label: "Transition…", detail: "how this slide arrives, with a live preview", section: "Motion", directives: []string{"_transition: dissolve"}, transition: "dissolve", more: true},
	{label: "Build list items", detail: "reveal each item on its own step, fading in", section: "Motion", directives: []string{"_build: items fade"}, text: "- ${First}\n- ${Second}\n- ${Third}"},
	{label: "Pause", detail: "what follows appears on the next step", section: "Motion", text: "<!-- pause -->\n\n${Revealed on the next step.}"},
	{label: "Speaker notes", detail: "only you see them while presenting (N)", section: "Speaker", text: "<!-- notes: ${What to say on this slide} -->"},
}

type slideTarget struct {
	k        int
	sp       markdown.Slide
	body     []string
	cursor   int
	followed bool
	version  uint64
}

func (p *Plugin) targetSlide(d plugin.Document, line int) (slideTarget, bool) {
	st := p.fresh(d)
	k := st.slideAt(line)
	if !p.validSlide(st, k) {
		return slideTarget{}, false
	}
	sp := st.slides[k]
	return slideTarget{
		k: k, sp: sp, body: slices.Clone(slide.Body(st.lines, sp)), cursor: line - sp.First,
		followed: k < st.count()-1, version: d.Buffer().Version(),
	}, true
}

func (t slideTarget) place(el element) placement {
	return placeElement(t.body, t.cursor, t.followed, el.directives, el.text, el.lead)
}

func elementItems() []plugin.PickItem {
	items := make([]plugin.PickItem, 0, len(slideElements))
	for _, el := range slideElements {
		items = append(items, plugin.PickItem{Label: el.label, Detail: el.detail, Section: el.section, Icon: icons.Deck, HasIcon: true, Data: el})
	}
	return items
}

func (a *author) pickElement(d plugin.Document) {
	p := a.p
	target, ok := p.targetSlide(d, d.Buffer().Cursor().Line)
	if !ok {
		return
	}
	var actions []plugin.PickAction
	if p.h.CommandEnabled(imageCommand) {
		actions = append(actions, plugin.PickAction{Label: "Insert Image from File…", Detail: "a picture from disk at the cursor", Icon: icons.Deck, HasIcon: true, Run: func() { p.h.RunCommand(imageCommand) }})
	}
	lp := p.openLivePreview(d)
	p.h.Pick(plugin.PickOptions{
		Title: "Slide Element", Placeholder: "Add to slide " + itoa(target.k+1) + ": band, image, columns, quote, diagram…", Items: elementItems(), Actions: actions,
		OnHighlight: func(item plugin.PickItem) {
			el, _ := item.Data.(element)
			lp.show(stagePreview{Body: previewBody(target.place(el).body), HasBody: true, Transition: el.transition})
		},
		OnAccept: func(item plugin.PickItem) {
			el, _ := item.Data.(element)
			if el.more {
				a.pickTransitionWith(d, target, lp)
				return
			}
			lp.close()
			a.insertElement(d, target, el)
		},
		OnCancel: lp.close,
	})
}

func (a *author) insertElement(d plugin.Document, target slideTarget, el element) {
	p := a.p
	if d.Buffer().Version() != target.version {
		next, ok := p.targetSlide(d, target.sp.First+max(target.cursor, 0))
		if !ok {
			return
		}
		target = next
	}
	pl := target.place(el)
	if !a.applyPlacement(d, target.sp, target.body, pl) {
		return
	}
	message := "Added " + el.label + " to slide " + itoa(target.k+1)
	if len(pl.marks) > 1 {
		message += ", Tab moves to the next field"
	}
	p.say(d, message)
}

func (a *author) completeElement(d plugin.Document, line int, el element) {
	p := a.p
	b := d.Buffer()
	target, ok := p.targetSlide(d, line)
	if !ok {
		return
	}
	at := line - target.sp.First
	if at < 0 || at >= len(target.body) {
		return
	}
	old := target.body
	target.body = slices.Delete(slices.Clone(old), at, at+1)
	target.cursor = at
	pl := target.place(el)
	b.BreakUndo()
	if !a.applyPlacement(d, target.sp, old, pl) {
		return
	}
	p.say(d, "Added "+el.label)
}
