package deck

import "mdoffice/internal/core/buffer"

const exampleDeck = "---\n" +
	"title: A tour of Deck\n" +
	"deck:\n" +
	"  theme: rainbow\n" +
	"  author: MDO\n" +
	"  date: December 2026\n" +
	"  header: A tour of Deck\n" +
	"  footer: Plain markdown, slides separated by ---\n" +
	"  paginate: true\n" +
	"  transition: fade\n" +
	"---\n" +
	"<!-- layout: title -->\n" +
	"# A Tour of Deck\n" +
	"\n" +
	"## Every slide feature in one plain markdown file\n" +
	"\n" +
	"MDO · press F5 to present\n" +
	"\n" +
	"<!-- notes: Welcome! Press N while presenting to see these notes. Everything here is ordinary markdown, open the file in Write to see how each slide is made. -->\n" +
	"\n" +
	"---\n" +
	"<!-- _transition: slide-up -->\n" +
	"## Find your way around\n" +
	"\n" +
	"- **Insert ▸ Slide Element…** adds bands, images, columns, quotes, diagrams with a live preview\n" +
	"- **Insert ▸ New Slide from Layout…** adds a ready-made slide\n" +
	"- **Deck Style…** restyles the whole deck, **Slide Transition…** previews motion\n" +
	"- Right-click a slide for Layout, Background, Band and Transition\n" +
	"- Type `<!--` or `:::` on an empty line for suggestions, hover a directive to see what it does\n" +
	"- After an insert, Tab jumps to the next field to fill in\n" +
	"\n" +
	"---\n" +
	"<!-- layout: section -->\n" +
	"# Part one\n" +
	"\n" +
	"## Fourteen layouts, one directive each\n" +
	"\n" +
	"---\n" +
	"\n" +
	"## The default layout\n" +
	"\n" +
	"Headings, paragraphs and lists flow from top to bottom.\n" +
	"\n" +
	"- One idea per slide\n" +
	"- **Bold**, *italic*, `code` and [links](https://example.com)\n" +
	"- Emoji are measured correctly 🎉 🌈 👩‍💻\n" +
	"\n" +
	"Notes:\n" +
	"The default layout needs no directive at all.\n" +
	"A Notes: paragraph at the end of a slide is for the speaker only.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: center -->\n" +
	"<!-- _band: frame -->\n" +
	"## Centred\n" +
	"\n" +
	"Everything on this slide sits in the middle,\n" +
	"framed by flag stripes at the top and the bottom.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: split -->\n" +
	"## Two columns\n" +
	"\n" +
	"- Plain text\n" +
	"- Version control\n" +
	"- Any terminal\n" +
	"\n" +
	"<!-- column -->\n" +
	"\n" +
	"- Present with F5\n" +
	"- Export to HTML\n" +
	"- Print to PDF\n" +
	"\n" +
	"---\n" +
	"<!-- layout: columns-3 -->\n" +
	"<!-- _band: left -->\n" +
	"## Three columns\n" +
	"\n" +
	"### Write\n" +
	"\n" +
	"Markdown with live styling.\n" +
	"\n" +
	"<!-- column -->\n" +
	"\n" +
	"### Calculate\n" +
	"\n" +
	"Tables with formulas.\n" +
	"\n" +
	"<!-- column -->\n" +
	"\n" +
	"### Present\n" +
	"\n" +
	"Slides from the same file.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: code -->\n" +
	"## Code, one step at a time\n" +
	"\n" +
	"```go {1|3-5|6-7}\n" +
	"package main\n" +
	"\n" +
	"func main() {\n" +
	"\tfor i := 1; i <= 3; i++ {\n" +
	"\t\tprintln(\"step\", i)\n" +
	"\t}\n" +
	"}\n" +
	"```\n" +
	"\n" +
	"???\n" +
	"Each group in {1|3-5|6-7} is one step: the other lines are dimmed.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: image-left -->\n" +
	"## A picture on the left\n" +
	"\n" +
	"The first drawing takes one half of the slide,\n" +
	"everything else sits beside it.\n" +
	"\n" +
	"```pixels\n" +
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
	"```\n" +
	"\n" +
	"---\n" +
	"<!-- layout: image-right -->\n" +
	"<!-- _band: bottom -->\n" +
	"## A picture on the right\n" +
	"\n" +
	"<!-- align: right -->\n" +
	"\n" +
	"Drawings are fenced pixels blocks,\n" +
	"edit them in Pixels.\n" +
	"\n" +
	"```pixels\n" +
	"size: 9x9\n" +
	"palette:\n" +
	"  .: transparent\n" +
	"  y: #FFED00 yellow\n" +
	"  o: #FF8C00 orange\n" +
	"---\n" +
	"....y....\n" +
	".y..y..y.\n" +
	"..yoooy..\n" +
	"..ooooo..\n" +
	"yyoooooyy\n" +
	"..ooooo..\n" +
	"..yoooy..\n" +
	".y..y..y.\n" +
	"....y....\n" +
	"```\n" +
	"\n" +
	"---\n" +
	"<!-- layout: image-right -->\n" +
	"## A photo from disk\n" +
	"\n" +
	"Pictures are ordinary markdown images.\n" +
	"If the file is missing you see a friendly placeholder.\n" +
	"\n" +
	"![The team on launch day](team-photo.png)\n" +
	"\n" +
	"---\n" +
	"<!-- layout: statement -->\n" +
	"<!-- _bg: gradient -->\n" +
	"<!-- _color: heading -->\n" +
	"Plain text outlives every file format.\n" +
	"\n" +
	"A statement slide: one huge sentence on a soft flag gradient.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: number -->\n" +
	"<!-- _class: spotlight -->\n" +
	"# 100%\n" +
	"\n" +
	"of this deck is plain markdown\n" +
	"\n" +
	"---\n" +
	"<!-- layout: quote -->\n" +
	"<!-- _band: diagonal -->\n" +
	"> Simplicity is prerequisite for reliability.\n" +
	"\n" +
	"— Edsger W. Dijkstra\n" +
	"\n" +
	"---\n" +
	"<!-- layout: bleed -->\n" +
	"\n" +
	"```pixels\n" +
	"size: 16x8\n" +
	"palette:\n" +
	"  s: #FF8C00 sky\n" +
	"  y: #FFED00 sun\n" +
	"  m: #732982 hills\n" +
	"  b: #004DFF sea\n" +
	"---\n" +
	"ssssssssssssssss\n" +
	"ssssssyyyyssssss\n" +
	"sssssyyyyyysssss\n" +
	"sssssyyyyyysssss\n" +
	"mmmssssssssssmmm\n" +
	"mmmmmmssssmmmmmm\n" +
	"bbbbbbbbbbbbbbbb\n" +
	"bbbbbbbbbbbbbbbb\n" +
	"```\n" +
	"\n" +
	"A full-bleed picture with its caption on a band.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: grid -->\n" +
	"<!-- _band: right -->\n" +
	"## The suite\n" +
	"\n" +
	"### Write\n" +
	"\n" +
	"Notes and documents\n" +
	"\n" +
	"### Mathlines\n" +
	"\n" +
	"Spreadsheets in tables\n" +
	"\n" +
	"### Deck\n" +
	"\n" +
	"Presentations\n" +
	"\n" +
	"### Pixels\n" +
	"\n" +
	"Pixel art\n" +
	"\n" +
	"---\n" +
	"<!-- layout: section -->\n" +
	"<!-- _bg: flag -->\n" +
	"# Part two\n" +
	"\n" +
	"## Content, colour and motion\n" +
	"\n" +
	"---\n" +
	"<!-- _band: side -->\n" +
	"## Callouts\n" +
	"\n" +
	"> [!NOTE]\n" +
	"> Useful information.\n" +
	"\n" +
	"> [!TIP]\n" +
	"> A better way to do it.\n" +
	"\n" +
	"> [!IMPORTANT]\n" +
	"> Something to remember.\n" +
	"\n" +
	"---\n" +
	"<!-- _band: side -->\n" +
	"## More callouts\n" +
	"\n" +
	"> [!WARNING]\n" +
	"> Needs your attention.\n" +
	"\n" +
	"> [!CAUTION]\n" +
	"> Could go wrong.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: split -->\n" +
	"## Where we are\n" +
	"\n" +
	"- [x] Write the slides\n" +
	"- [x] Pick a style\n" +
	"- [ ] Rehearse\n" +
	"\n" +
	"<!-- column -->\n" +
	"\n" +
	"**Launch readiness** `███████░░░` 70%\n" +
	"\n" +
	"**Rehearsal** `███░░░░░░░` 30%\n" +
	"\n" +
	"---\n" +
	"## A diagram, drawn on the slide\n" +
	"\n" +
	"```mermaid\n" +
	"flowchart LR\n" +
	"  A[Plain text] --> B[Slides]\n" +
	"  B --> C[HTML]\n" +
	"  B --> D[PDF]\n" +
	"```\n" +
	"\n" +
	"<!-- notes: Mermaid blocks are drawn as diagrams while presenting and in the export. -->\n" +
	"\n" +
	"---\n" +
	"<!-- _build: items fade -->\n" +
	"<!-- _band: banner -->\n" +
	"## Building a slide\n" +
	"\n" +
	"- Each list item\n" +
	"- fades in on\n" +
	"- its own step\n" +
	"\n" +
	"<!-- pause -->\n" +
	"\n" +
	"A pause reveals whatever follows it.\n" +
	"Try build: items appear, fade or slide.\n" +
	"\n" +
	"---\n" +
	"\n" +
	"## Numbers add up\n" +
	"\n" +
	"| Item    | Count | Price | Total  |\n" +
	"|:--------|------:|------:|-------:|\n" +
	"| Pens    |     4 |   1.5 | =B2*C2 |\n" +
	"| Paper   |     2 |     6 | =B3*C3 |\n" +
	"| Sum     | =SUM(B2:B3) |  | =SUM(D2:D3) |\n" +
	"\n" +
	"Formulas are computed live[^calc].\n" +
	"\n" +
	"[^calc]: By the same engine as Mathlines.\n" +
	"\n" +
	"---\n" +
	"<!-- layout: section -->\n" +
	"<!-- _transition: zoom -->\n" +
	"# Part three\n" +
	"\n" +
	"## Motion\n" +
	"\n" +
	"---\n" +
	"<!-- _transition: dissolve 900ms ease-in-out -->\n" +
	"## Transitions\n" +
	"\n" +
	"- `<!-- transition: fade -->` sets the deck's motion from here on\n" +
	"- `<!-- _transition: zoom 400ms -->` sets this slide only\n" +
	"- wipe, fade, slide-left, slide-right, slide-up, dissolve, zoom, typewriter\n" +
	"- add a duration like 800ms and an easing like ease-in-out\n" +
	"\n" +
	"This slide dissolved in over 900ms.\n" +
	"\n" +
	"---\n" +
	"<!-- _transition: hack -->\n" +
	"<!-- _bg: black -->\n" +
	"<!-- _color: success -->\n" +
	"<!-- _class: lead -->\n" +
	"# Zerocool\n" +
	"\n" +
	"Slides that decrypt themselves into place.\n" +
	"\n" +
	"<!-- notes: hack, glitch and matrix are the hacker transitions. For the whole deck in green on black, put style: zerocool under deck: in the front matter, or pick Zerocool in Deck Style. -->\n" +
	"\n" +
	"---\n" +
	"<!-- layout: statement -->\n" +
	"<!-- _transition: glitch -->\n" +
	"<!-- _bg: black -->\n" +
	"<!-- _color: success -->\n" +
	"Plain text, root access.\n" +
	"\n" +
	"---\n" +
	"<!-- _transition: matrix -->\n" +
	"<!-- _bg: black -->\n" +
	"<!-- _color: success -->\n" +
	"## Jack in with one keystroke\n" +
	"\n" +
	"```sh {1|2}\n" +
	"$ mdo talk.md\n" +
	"$ press F5\n" +
	"```\n" +
	"\n" +
	"---\n" +
	"<!-- _transition: typewriter -->\n" +
	"<!-- _band: frame -->\n" +
	"## Back to calm\n" +
	"\n" +
	"The typewriter transition types each slide in.\n" +
	"\n" +
	"---\n" +
	"<!-- bg: accent paper -->\n" +
	"<!-- band: top -->\n" +
	"## Sticky directives\n" +
	"\n" +
	"A directive without _ applies to this slide and every slide after it:\n" +
	"this two-colour gradient and the top band stay on.\n" +
	"\n" +
	"---\n" +
	"<!-- _class: invert -->\n" +
	"## Spot directives\n" +
	"\n" +
	"A directive with _ applies to one slide only:\n" +
	"this one is inverted, the sticky background carries on.\n" +
	"\n" +
	"---\n" +
	"<!-- bg: paper -->\n" +
	"<!-- band: none -->\n" +
	"<!-- _class: lead -->\n" +
	"# Thank you 🌈\n" +
	"\n" +
	"Make your own: File ▸ New Presentation, then Insert ▸ Slide Element…\n"

func (p *Plugin) newExamplePresentation() {
	d := p.h.NewDocument(exampleDeck)
	p.h.RevealPosition(d, buffer.Pos{})
	p.h.FocusEditor()
}
