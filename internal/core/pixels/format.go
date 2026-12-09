package pixels

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	BlockLanguage     = "pixels"
	DefaultSide       = 16
	maxReportedErrors = 64
)

type ParseError struct {
	Line    int
	Column  int
	Message string
}

func (e ParseError) Error() string {
	if e.Column > 0 {
		return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Message)
}

type ParseErrors []ParseError

func (e ParseErrors) Error() string {
	messages := make([]string, len(e))
	for i, problem := range e {
		messages[i] = problem.Error()
	}
	return strings.Join(messages, "; ")
}

func Format(c *Canvas) string { return strings.Join(FormatLines(c), "\n") + "\n" }

func FormatLines(c *Canvas) []string {
	lines := make([]string, 0, c.height+len(c.palette)+len(c.Meta)+3)
	lines = append(lines, fmt.Sprintf("size: %dx%d", c.width, c.height))
	lines = append(lines, validMeta(c.Meta)...)
	lines = append(lines, "palette:")
	keys := make([]rune, len(c.palette))
	for i, entry := range c.palette {
		keys[i] = entry.Key
		lines = append(lines, paletteLine(entry))
	}
	lines = append(lines, "---")
	row := make([]rune, c.width)
	for y := 0; y < c.height; y++ {
		for x := 0; x < c.width; x++ {
			row[x] = keys[c.pixels[y*c.width+x]]
		}
		lines = append(lines, string(row))
	}
	return lines
}

func paletteLine(entry PaletteEntry) string {
	value := "transparent"
	if !entry.Transparent {
		value = entry.Colour.Hex()
	}
	if entry.Name != "" {
		value += " " + entry.Name
	}
	return "  " + string(entry.Key) + ": " + value
}

func trimmedLine(line string) string { return strings.TrimRight(line, " \t\r") }

func describesEntry(line string, entry PaletteEntry) bool {
	p := &parser{usedKeys: map[rune]bool{}}
	p.parsePaletteEntry(0, trimmedLine(line))
	return len(p.problems) == 0 && len(p.palette) == 1 && p.palette[0] == entry
}

func keptPalette(c *Canvas, written map[rune]string) []string {
	lines := []string{"palette:"}
	for _, entry := range c.palette {
		if raw, known := written[entry.Key]; known && describesEntry(raw, entry) {
			lines = append(lines, raw)
			continue
		}
		lines = append(lines, paletteLine(entry))
	}
	return lines
}

func keptHeader(c *Canvas, header []string) ([]string, bool) {
	const (
		noSection = iota
		paletteSection
		metaSection
		droppedSection
	)
	written := map[rune]string{}
	section := noSection
	for _, raw := range header {
		line := trimmedLine(raw)
		switch {
		case line == "":
		case !isIndented(line):
			section = noSection
			if key, _, ok := headerField(line); ok && key == "palette" {
				section = paletteSection
			}
		case section == paletteSection:
			key, _ := utf8.DecodeRuneInString(strings.TrimSpace(line))
			if _, repeated := written[key]; !repeated {
				written[key] = raw
			}
		}
	}
	size := fmt.Sprintf("size: %dx%d", c.width, c.height)
	var kept, meta []string
	sizeDone, paletteDone := false, false
	section = noSection
	for _, raw := range header {
		line := trimmedLine(raw)
		if line == "" {
			if section != paletteSection && section != droppedSection {
				kept = append(kept, raw)
			}
			continue
		}
		if isIndented(line) {
			if section == metaSection {
				kept, meta = append(kept, raw), append(meta, line)
			}
			continue
		}
		key, value, ok := headerField(line)
		switch {
		case !ok:
			section = droppedSection
		case key == "size":
			section = noSection
			if sizeDone {
				continue
			}
			sizeDone = true
			if width, height, valid := sizeValue(value); valid && width == c.width && height == c.height {
				kept = append(kept, raw)
			} else {
				kept = append(kept, size)
			}
		case key == "palette":
			section = droppedSection
			if paletteDone {
				continue
			}
			paletteDone, section = true, paletteSection
			if value == "" {
				kept = append(kept, raw)
				kept = append(kept, keptPalette(c, written)[1:]...)
			} else {
				kept = append(kept, keptPalette(c, written)...)
			}
		default:
			section = metaSection
			kept, meta = append(kept, raw), append(meta, line)
		}
	}
	if !slices.Equal(validMeta(meta), validMeta(c.Meta)) || len(validMeta(meta)) != len(meta) {
		return nil, false
	}
	if !sizeDone {
		kept = append([]string{size}, kept...)
	}
	if !paletteDone {
		kept = append(kept, keptPalette(c, written)...)
	}
	return kept, true
}

func FormatLinesKeeping(c *Canvas, previous []string) []string {
	canonical := FormatLines(c)
	separator := -1
	for i, raw := range previous {
		if isSeparator(trimmedLine(raw)) {
			separator = i
			break
		}
	}
	if separator < 0 {
		return canonical
	}
	header, ok := keptHeader(c, previous[:separator])
	if !ok {
		return canonical
	}
	rows := canonical[len(canonical)-c.height:]
	lines := make([]string, 0, len(header)+1+len(rows))
	lines = append(lines, header...)
	lines = append(lines, previous[separator])
	written := previous[separator+1:]
	for y, row := range rows {
		if y < len(written) && trimmedLine(written[y]) == row {
			row = written[y]
		}
		lines = append(lines, row)
	}
	return lines
}

func sizeValue(value string) (width, height int, ok bool) {
	normalised := strings.NewReplacer("×", "x", "X", "x", "*", "x").Replace(value)
	left, right, found := strings.Cut(normalised, "x")
	width, widthErr := strconv.Atoi(strings.TrimSpace(left))
	height, heightErr := strconv.Atoi(strings.TrimSpace(right))
	return width, height, found && widthErr == nil && heightErr == nil && width >= 1 && height >= 1
}

func isIndented(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

func isSeparator(line string) bool {
	return len(line) >= 3 && strings.Trim(line, "-") == ""
}

func headerField(line string) (key, value string, ok bool) {
	colon := strings.IndexByte(line, ':')
	if colon <= 0 {
		return "", "", false
	}
	key = strings.TrimRight(line[:colon], " \t")
	for i := 0; i < len(key); i++ {
		b := key[i]
		letter := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
		if !letter && (i == 0 || !((b >= '0' && b <= '9') || b == '_' || b == '-')) {
			return "", "", false
		}
	}
	if key == "" {
		return "", "", false
	}
	return strings.ToLower(key), strings.TrimSpace(line[colon+1:]), true
}

func isReservedKey(key string) bool { return key == "size" || key == "palette" }

func breaksBlock(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	return strings.ContainsAny(line, "\r\n") ||
		strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") ||
		!utf8.ValidString(line)
}

func validMeta(meta []string) []string {
	var kept []string
	open := false
	for _, raw := range meta {
		line := strings.TrimRight(raw, " \t")
		switch {
		case line == "" || breaksBlock(line):
			open = false
		case isIndented(line):
			if open {
				kept = append(kept, line)
			}
		default:
			key, _, ok := headerField(line)
			open = ok && !isReservedKey(key)
			if open {
				kept = append(kept, line)
			}
		}
	}
	return kept
}

type parser struct {
	problems  ParseErrors
	width     int
	height    int
	palette   []PaletteEntry
	usedKeys  map[rune]bool
	meta      []string
	sizeSeen  bool
	truncated bool
}

func (p *parser) fail(line, column int, format string, args ...any) {
	if len(p.problems) < maxReportedErrors {
		p.problems = append(p.problems, ParseError{line + 1, column, fmt.Sprintf(format, args...)})
	}
}

func Parse(body string) (*Canvas, error) { return ParseLines(strings.Split(body, "\n")) }

func ParseLines(source []string) (*Canvas, error) {
	lines := make([]string, len(source))
	for i, line := range source {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	headerEnd, rowsStart := splitHeader(lines)
	p := &parser{usedKeys: map[rune]bool{}}
	p.parseHeader(lines[:headerEnd])
	if len(p.palette) == 0 {
		p.palette = DefaultPalette()
	}
	canvas := p.buildCanvas(lines, rowsStart)
	canvas.Meta = validMeta(p.meta)
	if len(p.problems) > 0 {
		return canvas, p.problems
	}
	return canvas, nil
}

func splitHeader(lines []string) (headerEnd, rowsStart int) {
	for i, line := range lines {
		if isSeparator(line) {
			return i, i + 1
		}
	}
	inSection := false
	for i, line := range lines {
		if line == "" {
			continue
		}
		if isIndented(line) {
			if !inSection {
				return i, i
			}
			continue
		}
		if _, _, ok := headerField(line); !ok {
			return i, i
		}
		inSection = true
	}
	return len(lines), len(lines)
}

func (p *parser) parseHeader(lines []string) {
	const (
		noSection = iota
		paletteSection
		metaSection
	)
	section := noSection
	for number, line := range lines {
		if line == "" {
			continue
		}
		if isIndented(line) {
			switch section {
			case paletteSection:
				p.parsePaletteEntry(number, line)
			case metaSection:
				p.meta = append(p.meta, line)
			default:
				p.fail(number, 0, "unexpected indented line")
			}
			continue
		}
		key, value, ok := headerField(line)
		if !ok {
			p.fail(number, 0, "expected \"key: value\"")
			section = noSection
			continue
		}
		switch key {
		case "size":
			section = noSection
			p.parseSize(number, value)
		case "palette":
			section = paletteSection
			if value != "" {
				p.fail(number, 0, "palette entries belong on the following indented lines")
			}
		default:
			section = metaSection
			p.meta = append(p.meta, line)
		}
	}
}

func (p *parser) parseSize(number int, value string) {
	if p.sizeSeen {
		p.fail(number, 0, "size is given more than once")
	}
	p.sizeSeen = true
	width, height, valid := sizeValue(value)
	if !valid {
		p.fail(number, 0, "size must look like 16x8")
		return
	}
	if width > MaxSide || height > MaxSide {
		p.fail(number, 0, "size is limited to %dx%d", MaxSide, MaxSide)
	}
	p.width, p.height = min(width, MaxSide), min(height, MaxSide)
}

func (p *parser) parsePaletteEntry(number int, line string) {
	text := strings.TrimSpace(line)
	key, keyLength := utf8.DecodeRuneInString(text)
	rest := strings.TrimLeft(text[keyLength:], " \t")
	if !strings.HasPrefix(rest, ":") {
		p.fail(number, 0, "palette entry must look like \"r: #E40303\"")
		return
	}
	if !ValidKey(key) {
		p.fail(number, 0, "palette key must be one printable character")
		return
	}
	if p.usedKeys[key] {
		p.fail(number, 0, "palette key %q is defined twice", string(key))
		return
	}
	fields := strings.Fields(rest[1:])
	if len(fields) == 0 {
		p.fail(number, 0, "palette entry %q has no colour", string(key))
		return
	}
	entry := PaletteEntry{Key: key, Name: strings.Join(fields[1:], " ")}
	switch strings.ToLower(fields[0]) {
	case "transparent", "none", "clear":
		entry.Transparent = true
	default:
		colour, err := ParseHex(fields[0])
		if err != nil {
			p.fail(number, 0, "colour %q must look like #RGB or #RRGGBB", fields[0])
			return
		}
		entry.Colour = colour
	}
	capacity := MaxPaletteSize - 1
	if entry.Transparent || containsTransparent(p.palette) {
		capacity = MaxPaletteSize
	}
	if len(p.palette) >= capacity {
		p.fail(number, 0, "palette is limited to %d entries including transparent", MaxPaletteSize)
		return
	}
	p.usedKeys[key] = true
	p.palette = append(p.palette, entry)
}

func (p *parser) buildCanvas(lines []string, rowsStart int) *Canvas {
	rowsEnd := len(lines)
	for rowsEnd > rowsStart && lines[rowsEnd-1] == "" {
		rowsEnd--
	}
	if rowsEnd-rowsStart > MaxSide {
		p.fail(rowsStart+MaxSide, 0, "drawing is limited to %d rows", MaxSide)
		rowsEnd = rowsStart + MaxSide
	}
	rows := make([][]rune, rowsEnd-rowsStart)
	width, height := p.width, max(p.height, len(rows))
	for i := range rows {
		row := []rune(lines[rowsStart+i])
		if len(row) > MaxSide {
			p.fail(rowsStart+i, MaxSide+1, "row is limited to %d pixels", MaxSide)
			row = row[:MaxSide]
		}
		rows[i] = row
		width = max(width, len(row))
	}
	if width == 0 {
		width = DefaultSide
	}
	if height == 0 {
		height = DefaultSide
	}
	canvas := NewWithPalette(width, height, p.palette)
	indexOf := make(map[rune]uint8, len(canvas.palette))
	for i, entry := range canvas.palette {
		indexOf[entry.Key] = uint8(i)
	}
	for y, row := range rows {
		for x, key := range row {
			if key == ' ' {
				continue
			}
			index, known := indexOf[key]
			if !known {
				p.fail(rowsStart+y, x+1, "%q is not in the palette", string(key))
				continue
			}
			canvas.pixels[y*width+x] = index
		}
	}
	return canvas
}
