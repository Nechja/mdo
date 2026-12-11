package export

import (
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/sheet"
)

type spanKind int

const (
	spanText spanKind = iota
	spanBold
	spanItalic
	spanStrike
	spanMark
	spanCode
	spanLink
	spanImage
	spanWiki
	spanTag
	spanFootnote
	spanBreak
	spanEntity
	spanMath
)

type span struct {
	kind     spanKind
	text     string
	children []span
	href     string
	title    string
	broken   bool
	number   int
	note     string
	anchor   string
	display  bool
}

type nodeKind int

const (
	nodeParagraph nodeKind = iota
	nodeHeading
	nodeCode
	nodeQuote
	nodeCallout
	nodeList
	nodeTable
	nodeRule
	nodePixels
	nodeDiagram
	nodePageBreak
	nodeAnchor
	nodeMath
	nodeFigure
)

type node struct {
	kind     nodeKind
	level    int
	id       string
	text     []span
	children []node
	items    []listItem
	ordered  bool
	loose    bool
	start    int
	lang     string
	code     []string
	table    *tableNode
	png      []byte
	svg      string
	width    int
	height   int
	callout  string
	caption  []span
}

type listItem struct {
	task   bool
	done   bool
	blocks []node
}

type tableCell struct {
	text    []span
	formula string
}

type tableNode struct {
	align []sheet.Alignment
	head  []tableCell
	rows  [][]tableCell
}

type footnote struct {
	id     string
	source string
	number int
	blocks []node
}

type tocEntry struct {
	level int
	id    string
	text  string
}

type document struct {
	lang      string
	title     string
	subtitle  string
	author    string
	date      string
	toc       bool
	titlePage bool
	headings  []tocEntry
	blocks    []node
	footnotes []footnote

	chapterNotes bool
}

type Resolver func(target, heading string) (href string, ok bool)

type Options struct {
	Name        string
	Resolve     Resolver
	LinkExt     string
	PixelScale  int
	TOC         bool
	Missing     func(file string) bool
	Rebase      func(href string, image bool) string
	Picture     func(href string) bool
	Locate      func(href string, wiki bool) string
	WebPicture  func()
	KeepBreaks  bool
	Title       string
	NotesBeside bool
	Within      func(from, target string) (note string, ok bool)
	WithinFile  func(file string) (note string, ok bool)
	Numbers     locale.Locale
	PlainLinks  bool
	TitlePage   bool
	Author      string
	Date        string
	Subtitle    string
	Language    string
	NoteTitles  map[string]string

	ChapterNotes bool
}
