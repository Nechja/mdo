package slide

import (
	"mdoffice/internal/core/locale"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/sheet"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/pixels"
)

type Layout uint8

const (
	LayoutAuto Layout = iota
	LayoutTitle
	LayoutCenter
	LayoutSplit
	LayoutCode
	LayoutSection
	LayoutColumns3
	LayoutImageLeft
	LayoutImageRight
	LayoutStatement
	LayoutNumber
	LayoutQuote
	LayoutBleed
	LayoutGrid
)

type Align uint8

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

type Meta struct {
	Title    string
	Theme    string
	Footer   string
	Author   string
	Date     string
	Align    Align
	Paginate bool
	Deck     bool
	Numbers  sheet.NumberStyle
	Style    Style
	Look     string
	Duration time.Duration
}

type BlockKind uint8

const (
	BlockHeading BlockKind = iota
	BlockParagraph
	BlockList
	BlockQuote
	BlockCode
	BlockTable
	BlockImage
	BlockPixels
	BlockRule
	BlockMath
	BlockColumnBreak
)

type TaskState uint8

const (
	TaskNone TaskState = iota
	TaskOpen
	TaskDone
)

type Item struct {
	Depth   int
	Ordered bool
	Marker  string
	Task    TaskState
	Text    []Run
	Step    int
}

type TableCell struct {
	Text     []Run
	Computed bool
}

type Table struct {
	Align []markdown.Align
	Rows  [][]TableCell
}

type Footnote struct {
	Label string
	Text  []Run
}

type Block struct {
	Kind     BlockKind
	Step     int
	Align    Align
	Level    int
	Text     []Run
	Items    []Item
	Callout  string
	Paras    [][]Run
	Lang     string
	Code     [][]Run
	Table    *Table
	Art      *pixels.Canvas
	Source   string
	Marks    [][]int
	ArtLines []string
	Scale    int
	Row      []Block
	lead     bool
}

type Slide struct {
	Index     int
	First     int
	Last      int
	Title     string
	Layout    Layout
	Notes     string
	Steps     int
	Blocks    []Block
	Footnotes []Footnote
	Text      string
	Spot      Style
	Build     Build
	layoutSet bool
}

type Deck struct {
	Meta   Meta
	Slides []*Slide
	Styles []Style
}

func (d *Deck) StyleOf(i int) Style {
	if i < 0 || i >= len(d.Slides) {
		return d.Meta.Style
	}
	return d.Slides[i].Spot.Over(d.Styles[i])
}

func Outline(lines []string, numbers locale.Locale) (Meta, []markdown.Slide) {
	meta := Meta{Paginate: true}
	spans := markdown.Slides(markdown.Lines(lines))
	if len(spans) > 0 && spans[0].First > 0 {
		meta = parseMeta(lines[:min(spans[0].First, len(lines))])
	}
	meta.Numbers = sheet.DocumentNumbers(lines, numbers)
	return meta, spans
}

func Body(lines []string, sp markdown.Slide) []string {
	first, last := min(max(sp.First, 0), len(lines)), min(sp.Last, len(lines)-1)
	if last < first {
		return nil
	}
	return lines[first : last+1]
}

func ParseOne(body []string, index int, sp markdown.Slide, meta Meta, inherited Style) *Slide {
	s := parseSlide(body, meta.Align, meta.Numbers, inherited)
	s.Index, s.First, s.Last = index, sp.First, sp.Last
	if sp.Title != "" {
		s.Title = sp.Title
	}
	if !s.layoutSet && index == 0 && s.looksLikeTitle() {
		s.Layout = LayoutTitle
	}
	return s
}

func Parse(lines []string) *Deck {
	return ParseExpanded(lines, locale.Locale{}, nil)
}

func ParseExpanded(lines []string, numbers locale.Locale, expand func(body []string) []string) *Deck {
	meta, spans := Outline(lines, numbers)
	d := &Deck{Meta: meta, Styles: StyleCascade(lines, spans, meta)}
	for i, sp := range spans {
		body := Body(lines, sp)
		if expand != nil {
			body = expand(body)
		}
		d.Slides = append(d.Slides, ParseOne(body, i, sp, meta, d.Styles[i]))
	}
	if d.Meta.Title == "" && len(d.Slides) > 0 {
		d.Meta.Title = d.Slides[0].Title
	}
	return d
}

func (s *Slide) looksLikeTitle() bool {
	hasTitle := false
	for _, b := range s.Blocks {
		switch b.Kind {
		case BlockHeading:
			hasTitle = hasTitle || b.Level == 1
		case BlockParagraph:
		default:
			return false
		}
	}
	return hasTitle && len(s.Blocks) <= 4
}

func (s *Slide) Empty() bool { return len(s.Blocks) == 0 && len(s.Footnotes) == 0 }

func (d *Deck) SlideAt(line int) int {
	for i := len(d.Slides) - 1; i > 0; i-- {
		if d.Slides[i].First <= line {
			return i
		}
	}
	return 0
}

func parseMeta(frontMatter []string) Meta {
	m := Meta{Paginate: true}
	inDeck := false
	for _, raw := range frontMatter {
		line := strings.TrimRight(raw, " \t\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" || trimmed == "..." || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indented := line != strings.TrimLeft(line, " \t")
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), unquote(strings.TrimSpace(value))
		if !indented {
			inDeck = key == "deck" && value == ""
			m.Deck = m.Deck || key == "deck"
			m.applyDocumentKey(key, value)
			continue
		}
		if inDeck {
			m.applyDeckKey(key, value)
		}
	}
	return m
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

func (m *Meta) applyDocumentKey(key, value string) {
	switch key {
	case "title":
		m.Title = value
	case "author":
		m.Author = value
	case "date":
		m.Date = value
	case "duration":
		m.Duration = ParseDuration(value)
	}
}

func ParseDuration(value string) time.Duration {
	value = strings.TrimSpace(strings.ToLower(value))
	if hours, minutes, ok := strings.Cut(value, ":"); ok {
		h, errH := strconv.Atoi(strings.TrimSpace(hours))
		m, errM := strconv.Atoi(strings.TrimSpace(minutes))
		if errH != nil || errM != nil || h < 0 || m < 0 || m >= 60 {
			return 0
		}
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
	}
	var total time.Duration
	unit := time.Hour
	for rest := value; rest != ""; {
		number := leadingNumber(rest)
		if number == "" {
			return 0
		}
		rest = strings.TrimSpace(rest[len(number):])
		word := leadingWord(rest)
		rest = strings.TrimSpace(strings.TrimPrefix(rest[len(word):], "."))
		n, err := strconv.ParseFloat(strings.Replace(number, ",", ".", 1), 64)
		if err != nil {
			return 0
		}
		next, ok := durationUnit(word, unit)
		if !ok {
			return 0
		}
		unit = next
		total += time.Duration(n * float64(next))
	}
	return total
}

func leadingNumber(s string) string {
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || end > 0 && (s[end] == '.' || s[end] == ',') && end+1 < len(s) && s[end+1] >= '0' && s[end+1] <= '9') {
		end++
	}
	return s[:end]
}

func leadingWord(s string) string {
	end := 0
	for _, r := range s {
		if !unicode.IsLetter(r) {
			break
		}
		end += utf8.RuneLen(r)
	}
	return s[:end]
}

func durationUnit(word string, previous time.Duration) (time.Duration, bool) {
	switch {
	case word == "":
		if previous == time.Hour {
			return time.Minute, true
		}
		return 0, false
	case strings.HasPrefix(word, "h"), strings.HasPrefix(word, "st"), strings.HasPrefix(word, "u"), strings.HasPrefix(word, "o"):
		return time.Hour, true
	case strings.HasPrefix(word, "m"):
		return time.Minute, true
	case word == "s", strings.HasPrefix(word, "se"):
		return time.Second, true
	}
	return 0, false
}

func (m *Meta) applyDeckKey(key, value string) {
	switch key {
	case "theme":
		m.Theme = value
	case "footer":
		m.Footer = value
	case "author":
		m.Author = value
	case "date":
		m.Date = value
	case "title":
		m.Title = value
	case "align":
		m.Align, _ = parseAlign(value)
	case "paginate":
		m.Paginate = truthy(value)
	case "duration":
		m.Duration = ParseDuration(value)
	case "style", "look":
		m.Look = strings.ToLower(strings.TrimSpace(value))
	}
	m.Style.apply(key, value)
}

func truthy(v string) bool {
	switch strings.ToLower(v) {
	case "false", "no", "off", "0":
		return false
	}
	return true
}

func parseAlign(v string) (Align, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "left":
		return AlignLeft, true
	case "center", "centre", "middle":
		return AlignCenter, true
	case "right":
		return AlignRight, true
	}
	return AlignLeft, false
}

var layoutNames = []string{"default", "title", "section", "center", "split", "columns-3", "code", "image-left", "image-right", "statement", "number", "quote", "bleed", "grid"}

var layoutAliases = map[string]Layout{
	"default": LayoutAuto, "auto": LayoutAuto, "content": LayoutAuto,
	"title": LayoutTitle, "cover": LayoutTitle,
	"section": LayoutSection, "divider": LayoutSection, "chapter": LayoutSection,
	"center": LayoutCenter, "centre": LayoutCenter, "centered": LayoutCenter, "centred": LayoutCenter,
	"split": LayoutSplit, "columns": LayoutSplit, "two-column": LayoutSplit, "two-columns": LayoutSplit, "columns-2": LayoutSplit,
	"columns-3": LayoutColumns3, "three-column": LayoutColumns3, "three-columns": LayoutColumns3,
	"code":       LayoutCode,
	"image-left": LayoutImageLeft, "picture-left": LayoutImageLeft,
	"image-right": LayoutImageRight, "picture-right": LayoutImageRight,
	"statement": LayoutStatement, "big": LayoutStatement,
	"number": LayoutNumber, "big-number": LayoutNumber,
	"quote": LayoutQuote,
	"bleed": LayoutBleed, "full-bleed": LayoutBleed, "picture": LayoutBleed, "image": LayoutBleed,
	"grid": LayoutGrid, "cards": LayoutGrid,
}

func parseLayout(v string) (Layout, bool) {
	l, ok := layoutAliases[strings.ToLower(strings.TrimSpace(v))]
	return l, ok
}

func LayoutNames() []string { return append([]string(nil), layoutNames...) }

func (l Layout) Name() string {
	switch l {
	case LayoutAuto:
		return "default"
	case LayoutSplit:
		return "split"
	}
	for name, v := range layoutAliases {
		if v == l && contains(layoutNames, name) {
			return name
		}
	}
	return "default"
}
