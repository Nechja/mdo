package code

import (
	"strings"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/proofing"
)

type diagnosticSource struct{ p *Plugin }

func (p *Plugin) attachProblems() {
	if p.problems {
		return
	}
	p.problems = true
	proofing.Attach(p.h, ID, diagnosticSource{p})
}

func (p *Plugin) registerDiagnostics() {
	p.h.AddDecorator(p.decorateDiagnostics)
	p.h.AddHoverProvider(p.hover)
}

func (s diagnosticSource) Kind() proofing.Kind { return proofing.Grammar }

func (s diagnosticSource) Problems(d plugin.Document) []proofing.Problem {
	diags := s.p.lsp.diags[d.Path()]
	if len(diags) == 0 || d.Path() == "" {
		return nil
	}
	out := make([]proofing.Problem, 0, len(diags))
	b := d.Buffer()
	for _, g := range diags {
		r := clampRange(b, g.Range)
		out = append(out, proofing.Problem{
			Kind: proofing.Grammar, Range: r, Excerpt: excerptOf(b, r), Message: diagnosticMessage(g),
		})
	}
	return out
}

func diagnosticMessage(g cc.Diagnostic) string {
	msg := strings.ReplaceAll(strings.TrimSpace(g.Message), "\n", " ")
	if g.Source != "" && !strings.HasPrefix(msg, g.Source+":") {
		msg = g.Source + ": " + msg
	}
	return severityLabel(g.Severity) + " · " + msg
}

func severityLabel(s cc.Severity) string {
	switch s {
	case cc.SeverityWarning:
		return "warning"
	case cc.SeverityInformation:
		return "info"
	case cc.SeverityHint:
		return "hint"
	}
	return "error"
}

func clampRange(b *buffer.Buffer, r buffer.Range) buffer.Range {
	r.Start, r.End = b.Clamp(r.Start), b.Clamp(r.End)
	if r.End.Compare(r.Start) < 0 {
		r.End = r.Start
	}
	return r
}

func excerptOf(b *buffer.Buffer, r buffer.Range) string {
	line := b.Line(r.Start.Line)
	end := len(line)
	if r.End.Line == r.Start.Line {
		end = r.End.Col
	}
	if r.Start.Col >= end {
		return strings.TrimSpace(line)
	}
	return line[r.Start.Col:end]
}

func (s diagnosticSource) Actions(plugin.Document, proofing.Problem) []plugin.MenuItem {
	return []plugin.MenuItem{{Title: "No quick fixes from the language server yet", Enabled: func() bool { return false }}}
}

func (s diagnosticSource) Fix(plugin.Document, proofing.Problem) bool { return false }

func (s diagnosticSource) Dismiss(plugin.Document, proofing.Problem) {}

func (s diagnosticSource) Revision() uint64 { return s.p.lsp.revision }

func (p *Plugin) decorateDiagnostics(d plugin.Document, line int) plugin.LineDecorations {
	diags := p.lsp.diags[d.Path()]
	if len(diags) == 0 {
		return plugin.LineDecorations{}
	}
	var out plugin.LineDecorations
	b := d.Buffer()
	worst := cc.Severity(0)
	for _, g := range diags {
		if g.Range.Start.Line > line || g.Range.End.Line < line {
			continue
		}
		start, end := 0, len(b.Line(line))
		if g.Range.Start.Line == line {
			start = min(g.Range.Start.Col, end)
		}
		if g.Range.End.Line == line {
			end = min(max(g.Range.End.Col, start), end)
		}
		if end == start && end < len(b.Line(line)) {
			end = start + 1
		}
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: start, End: end, Role: diagnosticRole(g.Severity), Priority: plugin.LayerError, KeepForeground: true})
		if worst == 0 || g.Severity < worst {
			worst = g.Severity
		}
	}
	if worst != 0 && len(out.Spans) > 0 {
		glyph, role := "●", theme.GutterError
		switch worst {
		case cc.SeverityWarning:
			glyph, role = "▲", theme.GutterWarning
		case cc.SeverityInformation, cc.SeverityHint:
			glyph, role = "•", theme.GutterInfo
		}
		out.Gutter = append(out.Gutter, plugin.GutterMark{Glyph: glyph, Role: role})
	}
	return out
}

func diagnosticRole(s cc.Severity) theme.Role {
	switch s {
	case cc.SeverityWarning:
		return theme.DiagWarning
	case cc.SeverityInformation, cc.SeverityHint:
		return theme.DiagInfo
	}
	return theme.DiagError
}

func (p *Plugin) localSignature(d plugin.Document, pos buffer.Pos) (string, string, buffer.Range, bool) {
	if d.Buffer().LineCount() > maxBreadcrumbLines {
		return "", "", buffer.Range{}, false
	}
	line := d.Buffer().Line(pos.Line)
	start, end, ok := cc.IdentifierAt(line, pos.Col)
	if !ok {
		return "", "", buffer.Range{}, false
	}
	name := line[start:end]
	at := buffer.Range{Start: buffer.Pos{Line: pos.Line, Col: start}, End: buffer.Pos{Line: pos.Line, Col: end}}
	for _, s := range p.symbolsOf(d) {
		if s.Name != name || s.Detail == "" || s.Select.Start.Line == pos.Line {
			continue
		}
		title := s.Kind.Label() + " " + name
		if s.Container != "" {
			title += " in " + s.Container
		}
		return title + " · line " + itoa(s.Select.Start.Line+1), s.Detail, at, true
	}
	return "", "", buffer.Range{}, false
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	if !isCode(d) {
		return plugin.Hover{}, false
	}
	var lines []string
	var at buffer.Range
	for _, g := range p.lsp.diags[d.Path()] {
		r := clampRange(d.Buffer(), g.Range)
		if r.Start.Compare(pos) <= 0 && pos.Compare(r.End) <= 0 {
			lines = append(lines, diagnosticMessage(g))
			at = r
		}
	}
	if info, r, ok := p.lsp.hoverAt(d, pos); ok {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, info...)
		at = r
	} else if p.lsp.clientFor(d) == nil || p.lsp.clientFor(d).state != serverReady {
		if title, detail, r, ok := p.localSignature(d, pos); ok && len(lines) == 0 {
			return plugin.Hover{Range: r, Title: title, Lines: []string{detail}}, true
		}
	}
	if len(lines) == 0 {
		return plugin.Hover{}, false
	}
	return plugin.Hover{Range: at, Lines: lines}, true
}
