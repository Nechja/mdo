package markdown

import (
	"bytes"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type Stats struct {
	Words int

	Chars         int
	CharsNoSpaces int

	ReadingTime time.Duration
}

var entities = map[string]string{
	"&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": `"`, "&apos;": "'", "&nbsp;": " ",
}

func appendPlain(dst []byte, line string, spans []Span) []byte {
	pos := 0
	prev := KindText
	for k, sp := range spans {
		if sp.Start < pos || sp.End > len(line) {
			continue
		}

		if !(prev == KindLinkURL && sp.Kind == KindLinkTitle) {
			dst = append(dst, line[pos:sp.Start]...)
		}
		pos = sp.End
		prev = sp.Kind
		text := line[sp.Start:sp.End]
		switch sp.Kind {
		case KindLinkURL, KindLinkTitle, KindLinkRef, KindHTMLTag, KindHTMLComment,
			KindFootnote, KindCalloutMarker, KindTaskUnchecked, KindTaskChecked,
			KindRule, KindFenceInfo:
		case KindEscape:
			dst = append(dst, text[1:]...)
		case KindEntity:
			if r, ok := entities[text]; ok {
				text = r
			}
			dst = append(dst, text...)
		case KindWikiTarget, KindWikiHeading:

			aliased := false
			for j := k + 1; j < len(spans) && j <= k+3; j++ {
				kind := spans[j].Kind
				if kind == KindWikiAlias {
					aliased = true
				}
				if kind != KindWikiHeading && kind != KindWikiMarker {
					break
				}
			}
			if !aliased {
				dst = append(dst, text...)
			}
		default:
			if !sp.Kind.IsMarker() {
				dst = append(dst, text...)
			}
		}
	}
	return append(dst, line[pos:]...)
}

func PlainText(line string, spans []Span) string {
	if len(spans) == 0 {
		return line
	}
	return string(appendPlain(nil, line, spans))
}

func isCJK(r rune) bool {
	return r >= 0x2E80 && unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

type counter struct {
	Stats
	cjk int
}

func (c *counter) add(b []byte) {
	inWord := false
	state := -1
	for len(b) > 0 {
		var r rune
		if b[0] < utf8.RuneSelf && (len(b) == 1 || b[1] < utf8.RuneSelf) && b[0] != '\r' {
			r = rune(b[0])
			b = b[1:]
			state = -1
		} else {
			var cluster []byte
			cluster, b, _, state = uniseg.FirstGraphemeCluster(b, state)
			r, _ = utf8.DecodeRune(cluster)
		}
		c.Chars++
		switch {
		case unicode.IsSpace(r):
			inWord = false
			continue
		case isCJK(r):
			c.Words++
			c.cjk++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if !inWord {
				c.Words++
				inWord = true
			}
		}
		c.CharsNoSpaces++
	}
}

func Count(src Source) Stats {
	var c counter
	var st State
	var buf []byte
	n := src.Len()
	for i := 0; i < n; i++ {
		line := src.Line(i)
		if st.mode == ModeFence {
			if off, class := fenceSplit(line, st); class == fenceContent {
				c.add([]byte(line[off:]))
				continue
			}
		}
		next := ""
		if i+1 < n {
			next = src.Line(i + 1)
		}
		spans, out, info := TokenizeLine(line, next, st)
		st = out
		if info.Block == BlockFrontMatter || info.Block == BlockFence {
			continue
		}
		buf = appendPlain(buf[:0], line, spans)

		c.add(bytes.TrimSpace(buf))
	}
	minutes := float64(c.Words-c.cjk)/230 + float64(c.cjk)/500
	c.ReadingTime = time.Duration(minutes*60+0.5) * time.Second
	return c.Stats
}
