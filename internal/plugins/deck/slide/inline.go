package slide

import (
	"html"
	"strings"

	"mdoffice/internal/core/markdown"
)

type Run struct {
	Text  string
	Kind  markdown.Kind
	Flags markdown.Flags
	Break bool
	URL   string
}

func (r Run) Image() bool { return r.Kind == markdown.KindImageAlt }

func inlineText(text string) []Run {
	spans, _ := markdown.Tokenize(text, markdown.State{})
	return inlineRuns(text, spans, 0)
}

func PlainInline(text string) string {
	trimmed := strings.TrimLeft(text, " \t")
	indent := text[:len(text)-len(trimmed)]
	for _, bullet := range []string{"- ", "* ", "+ "} {
		if rest, ok := strings.CutPrefix(trimmed, bullet); ok {
			return indent + "• " + plainRuns(inlineText(rest))
		}
	}
	return indent + plainRuns(inlineText(trimmed))
}

func inlineRuns(line string, spans []markdown.Span, from int) []Run {
	var runs []Run
	pos := from
	plain := func(to int) {
		if to > pos {
			runs = append(runs, Run{Text: line[pos:to]})
		}
	}
	for i, sp := range spans {
		if sp.End <= from || sp.Start < pos {
			continue
		}
		plain(sp.Start)
		pos = sp.End
		text := line[sp.Start:sp.End]
		switch sp.Kind {
		case markdown.KindHardBreak:
			runs = append(runs, Run{Break: true})
		case markdown.KindLinkURL:
			attachURL(runs, destination(text))
		case markdown.KindLinkTitle, markdown.KindLinkRef, markdown.KindHTMLComment,
			markdown.KindTaskChecked, markdown.KindTaskUnchecked, markdown.KindCalloutMarker:
		case markdown.KindHTMLTag:
			if isLineBreakTag(text) {
				runs = append(runs, Run{Break: true})
			}
		case markdown.KindWikiTarget, markdown.KindWikiHeading:
			if !wikiHasAlias(spans[i+1:]) {
				runs = append(runs, Run{Text: text, Kind: sp.Kind, Flags: sp.Flags})
			}
		case markdown.KindEscape:
			runs = append(runs, Run{Text: strings.TrimPrefix(text, `\`), Flags: sp.Flags})
		case markdown.KindEntity:
			runs = append(runs, Run{Text: html.UnescapeString(text), Flags: sp.Flags})
		case markdown.KindFootnote:
			runs = append(runs, Run{Text: footnoteLabel(text), Kind: sp.Kind})
		default:
			if sp.Kind.IsMarker() {
				continue
			}
			runs = append(runs, Run{Text: text, Kind: sp.Kind, Flags: sp.Flags})
		}
	}
	plain(len(line))
	return trimRuns(runs)
}

func attachURL(runs []Run, url string) {
	for i := len(runs) - 1; i >= 0; i-- {
		r := &runs[i]
		if r.URL != "" || !(r.Flags.Has(markdown.FlagLink) || r.Image()) {
			return
		}
		r.URL = url
		if r.Image() {
			return
		}
	}
}

func destination(text string) string {
	text = strings.TrimSpace(text)
	if len(text) >= 2 && text[0] == '<' && text[len(text)-1] == '>' {
		text = text[1 : len(text)-1]
	}
	var b strings.Builder
	plain := 0
	for i := 0; i+1 < len(text); i++ {
		if text[i] == '\\' && strings.IndexByte(asciiPunctuation, text[i+1]) >= 0 {
			b.WriteString(html.UnescapeString(text[plain:i]))
			b.WriteByte(text[i+1])
			i++
			plain = i + 1
		}
	}
	b.WriteString(html.UnescapeString(text[plain:]))
	return b.String()
}

const asciiPunctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

func isLineBreakTag(tag string) bool {
	t := strings.ToLower(strings.Join(strings.Fields(tag), ""))
	return t == "<br>" || t == "<br/>"
}

func wikiHasAlias(rest []markdown.Span) bool {
	for _, sp := range rest {
		switch sp.Kind {
		case markdown.KindWikiAlias:
			return true
		case markdown.KindWikiMarker, markdown.KindWikiHeading:
		default:
			return false
		}
	}
	return false
}

func footnoteLabel(ref string) string {
	label := strings.TrimPrefix(ref, "[^")
	label = strings.TrimSuffix(label, ":")
	return strings.TrimSuffix(label, "]")
}

func trimRuns(runs []Run) []Run {
	for len(runs) > 0 && !runs[0].Break {
		runs[0].Text = strings.TrimLeft(runs[0].Text, " \t")
		if runs[0].Text != "" {
			break
		}
		runs = runs[1:]
	}
	for len(runs) > 0 && !runs[len(runs)-1].Break {
		last := &runs[len(runs)-1]
		last.Text = strings.TrimRight(last.Text, " \t")
		if last.Text != "" {
			break
		}
		runs = runs[:len(runs)-1]
	}
	return runs
}

func joinRuns(a, b []Run) []Run {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	if !a[len(a)-1].Break {
		a = append(a, Run{Text: " "})
	}
	return append(a, b...)
}

func plainRuns(runs []Run) string {
	var b strings.Builder
	for _, r := range runs {
		if r.Break {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(r.Text)
	}
	return strings.TrimSpace(b.String())
}
