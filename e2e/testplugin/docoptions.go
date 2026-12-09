package testplugin

import (
	"path"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const codeLikePrefix = "Guides"

func codeLike(d plugin.Document) bool { return strings.HasPrefix(path.Base(d.Path()), codeLikePrefix) }

func (p *Plugin) registerDocumentOptions() {
	p.h.AddDocumentOptions(func(d plugin.Document) (plugin.DocumentOptions, bool) {
		if !codeLike(d) {
			return plugin.DocumentOptions{}, false
		}
		return plugin.DocumentOptions{NoWrap: true, IndentGuides: true, StickyScroll: true}, true
	})
	p.h.AddBreadcrumbProvider(func(d plugin.Document, pos buffer.Pos) []plugin.Crumb {
		if !codeLike(d) || pos.Line == 0 {
			return nil
		}
		crumbs := []plugin.Crumb{{Text: d.Name()}}
		for _, f := range indentFolds(d) {
			if f.Start < pos.Line && pos.Line <= f.End {
				line := f.Start
				crumbs = append(crumbs, plugin.Crumb{Text: strings.TrimSpace(d.Buffer().Line(line)), Run: func() {
					p.h.RevealPosition(d, buffer.Pos{Line: line})
					d.Buffer().MoveTo(buffer.Pos{Line: line}, false)
				}})
			}
		}
		return crumbs
	})
	p.h.AddFoldProvider(func(d plugin.Document) []plugin.FoldRange {
		if !codeLike(d) {
			return nil
		}
		return indentFolds(d)
	})
}

func indentOf(text string) (int, bool) {
	trimmed := strings.TrimLeft(text, " ")
	return len(text) - len(trimmed), trimmed == ""
}

func indentFolds(d plugin.Document) []plugin.FoldRange {
	b := d.Buffer()
	var out []plugin.FoldRange
	for line := 0; line < b.LineCount()-1; line++ {
		indent, blank := indentOf(b.Line(line))
		if blank {
			continue
		}
		end := line
		for next := line + 1; next < b.LineCount(); next++ {
			ni, nb := indentOf(b.Line(next))
			if nb {
				continue
			}
			if ni <= indent {
				break
			}
			end = next
		}
		if end > line {
			out = append(out, plugin.FoldRange{Start: line, End: end})
		}
	}
	return out
}
