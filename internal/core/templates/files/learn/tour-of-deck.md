---
template:
  name: A Tour of Deck
  kind: learn
  description: every slide feature in one plain markdown file
  order: 40
title: A tour of Deck
deck:
  theme: rainbow
  author: MDO
  date: December 2026
  header: A tour of Deck
  footer: Plain markdown, slides separated by ---
  paginate: true
  transition: fade
---
<!-- layout: title -->
# A Tour of Deck

## Every slide feature in one plain markdown file

MDO · press F5 to present

<!-- notes: Welcome! Press N while presenting to see these notes. Everything here is ordinary markdown, open the file in Write to see how each slide is made. -->

---
<!-- _transition: slide-up -->
## Find your way around

- **Insert ▸ Slide Element…** adds bands, images, columns, quotes, diagrams with a live preview
- **Insert ▸ New Slide from Layout…** adds a ready-made slide
- **Deck Style…** changes the look of the whole deck, **Slide Transition…** previews motion
- Right-click a slide for Layout, Background, Band and Transition
- Type `<!--` or `:::` on an empty line for suggestions, hover a directive to see what it does
- After an insert, Tab jumps to the next field to fill in

---
<!-- layout: section -->
# Part one

## Fourteen layouts, one directive each

---

## The default layout

Headings, paragraphs and lists flow from top to bottom.

- One idea per slide
- **Bold**, *italic*, `code` and [links](https://example.com)
- Emoji are measured correctly 🎉 🌈 👩‍💻

Notes:
The default layout needs no directive at all.
A Notes: paragraph at the end of a slide is for the speaker only.

---
<!-- layout: center -->
<!-- _band: frame -->
## In the middle

Everything on this slide sits in the middle,
framed by flag stripes at the top and the bottom.

---
<!-- layout: split -->
## Two columns

- Plain text
- Version control
- Any terminal

<!-- column -->

- Present with F5
- Export to HTML
- Print to PDF

---
<!-- layout: columns-3 -->
<!-- _band: left -->
## Three columns

### Write

Markdown with live styling.

<!-- column -->

### Calculate

Tables with formulas.

<!-- column -->

### Present

Slides from the same file.

---
<!-- layout: code -->
## Code, one step at a time

```go {1|3-5|6-7}
package main

func main() {
	for i := 1; i <= 3; i++ {
		println("step", i)
	}
}
```

???
Each group in {1|3-5|6-7} is one step: the other lines are dimmed.

---
<!-- layout: image-left -->
## A picture on the left

The first drawing takes one half of the slide,
everything else sits beside it.

```pixels
size: 11x9
palette:
  .: transparent
  r: #E40303 red
  w: #FFFFFF white
---
..rr...rr..
.rrrr.rrrr.
rrwrrrrrrrr
rwrrrrrrrrr
rrrrrrrrrrr
.rrrrrrrrr.
..rrrrrrr..
...rrrrr...
.....r.....
```

---
<!-- layout: image-right -->
<!-- _band: bottom -->
## A picture on the right

<!-- align: right -->

Drawings are fenced pixels blocks,
edit them in Pixels.

```pixels
size: 9x9
palette:
  .: transparent
  y: #FFED00 yellow
  o: #FF8C00 orange
---
....y....
.y..y..y.
..yoooy..
..ooooo..
yyoooooyy
..ooooo..
..yoooy..
.y..y..y.
....y....
```

---
<!-- layout: image-right -->
## A photo from disk

Pictures are ordinary markdown images.
If the file is missing you see a friendly placeholder.

![The team on launch day](team-photo.png)

---
<!-- layout: statement -->
<!-- _bg: gradient -->
<!-- _color: heading -->
Plain text outlives every file format.

A statement slide: one huge sentence on a soft flag gradient.

---
<!-- layout: number -->
<!-- _class: spotlight -->
# 100%

of this deck is plain markdown

---
<!-- layout: quote -->
<!-- _band: diagonal -->
> Keep it simple, then make it simpler.

— an old rule of thumb

---
<!-- layout: bleed -->

```pixels
size: 16x8
palette:
  s: #FF8C00 sky
  y: #FFED00 sun
  m: #732982 hills
  b: #004DFF sea
---
ssssssssssssssss
ssssssyyyyssssss
sssssyyyyyysssss
sssssyyyyyysssss
mmmssssssssssmmm
mmmmmmssssmmmmmm
bbbbbbbbbbbbbbbb
bbbbbbbbbbbbbbbb
```

A full-bleed picture with its caption on a band.

---
<!-- layout: grid -->
<!-- _band: right -->
## The suite

### Write

Notes and documents

### Sheets

Spreadsheets in tables

### Deck

Presentations

### Pixels

Pixel art

---
<!-- layout: section -->
<!-- _bg: flag -->
# Part two

## Content, style and motion

---
<!-- _band: side -->
## Boxes that stand out

> [!NOTE]
> Useful information.

> [!TIP]
> A better way to do it.

> [!IMPORTANT]
> Something to remember.

---
<!-- _band: side -->
## More boxes that stand out

> [!WARNING]
> Needs your attention.

> [!CAUTION]
> Could go wrong.

---
<!-- layout: split -->
## Where we are

- [x] Write the slides
- [x] Pick a style
- [ ] Rehearse

<!-- column -->

**Launch readiness** `███████░░░` 70%

**Rehearsal** `███░░░░░░░` 30%

---
## A diagram, drawn on the slide

```mermaid
flowchart LR
  A[Plain text] --> B[Slides]
  B --> C[HTML]
  B --> D[PDF]
```

<!-- notes: Mermaid blocks are drawn as diagrams while presenting and in the export. -->

---
<!-- _build: items fade -->
<!-- _band: banner -->
## Building a slide

- Each list item
- fades in on
- its own step

<!-- pause -->

A pause reveals whatever follows it.
Try build: items appear, fade or slide.

---

## Numbers add up

| Item    | Count | Price | Total  |
|:--------|------:|------:|-------:|
| Pens    |     4 |   1.5 | =B2*C2 |
| Paper   |     2 |     6 | =B3*C3 |
| Sum     | =SUM(B2:B3) |  | =SUM(D2:D3) |

Formulas are computed live[^calc].

[^calc]: By the same engine as the spreadsheets.

---
<!-- layout: section -->
<!-- _transition: zoom -->
# Part three

## Motion

---
<!-- _transition: dissolve 900ms ease-in-out -->
## Transitions

- `<!-- transition: fade -->` sets the deck's motion from here on
- `<!-- _transition: zoom 400ms -->` sets this slide only
- wipe, fade, slide-left, slide-right, slide-up, dissolve, zoom, typewriter
- add a duration like 800ms and an easing like ease-in-out

This slide dissolved in over 900ms.

---
<!-- _transition: hack -->
<!-- _bg: black -->
<!-- _color: success -->
<!-- _class: lead -->
# Hacker mode

Slides that type themselves into place.

<!-- notes: hack, glitch and matrix are the hacker transitions. For the whole deck in green on black, put style: zerocool under deck: in the front matter, or pick Zerocool in Deck Style. -->

---
<!-- layout: statement -->
<!-- _transition: glitch -->
<!-- _bg: black -->
<!-- _color: success -->
Plain text, root access.

---
<!-- _transition: matrix -->
<!-- _bg: black -->
<!-- _color: success -->
## Jack in with one keystroke

```sh {1|2}
$ mdo talk.md
$ press F5
```

---
<!-- _transition: typewriter -->
<!-- _band: frame -->
## Back to calm

The typewriter transition types each slide in.

---
<!-- bg: accent paper -->
<!-- band: top -->
## Sticky directives

A directive without _ applies to this slide and every slide after it:
this two-tone gradient and the top band stay on.

---
<!-- _class: invert -->
## Spot directives

A directive with _ applies to one slide only:
this one is inverted, the sticky background carries on.

---
<!-- bg: paper -->
<!-- band: none -->
<!-- _class: lead -->
# Thank you 🌈

Make your own: File ▸ New Presentation, then Insert ▸ Slide Element…
