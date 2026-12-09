package lsp

import (
	"encoding/json"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/code"
)

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type lspRange struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type textDocument struct {
	URI string `json:"uri"`
}

type positionParams struct {
	TextDocument textDocument `json:"textDocument"`
	Position     position     `json:"position"`
}

type locationOrLink struct {
	URI                  string    `json:"uri"`
	Range                *lspRange `json:"range"`
	TargetURI            string    `json:"targetUri"`
	TargetSelectionRange *lspRange `json:"targetSelectionRange"`
	TargetRange          *lspRange `json:"targetRange"`
}

func pathToURI(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func uriToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	p := u.Path
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return path.Clean(p)
}

func utf16Units(line string, byteCol int) int {
	byteCol = min(max(byteCol, 0), len(line))
	units := 0
	for i, r := range line {
		if i >= byteCol {
			break
		}
		units += max(utf16.RuneLen(r), 1)
	}
	return units
}

func byteOffset(line string, units int) int {
	n := 0
	for i, r := range line {
		w := max(utf16.RuneLen(r), 1)
		if n+w > units {
			return i
		}
		n += w
	}
	return len(line)
}

func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

type lineSource func(path string) []string

func (src lineSource) line(p string, n int) string {
	lines := src(p)
	if n < 0 || n >= len(lines) {
		return ""
	}
	return lines[n]
}

func (src lineSource) toLSP(p string, pos buffer.Pos) position {
	return position{Line: max(pos.Line, 0), Character: utf16Units(src.line(p, pos.Line), pos.Col)}
}

func (src lineSource) fromLSP(p string, pos position) buffer.Pos {
	line := src.line(p, pos.Line)
	return buffer.Pos{Line: max(pos.Line, 0), Col: byteOffset(line, pos.Character)}
}

func (src lineSource) rangeFrom(p string, r lspRange) buffer.Range {
	return buffer.Range{Start: src.fromLSP(p, r.Start), End: src.fromLSP(p, r.End)}
}

func decodeLocations(raw json.RawMessage, src lineSource) ([]code.Location, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var items []locationOrLink
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
	} else {
		var one locationOrLink
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, err
		}
		items = []locationOrLink{one}
	}
	out := make([]code.Location, 0, len(items))
	for _, it := range items {
		uri, r := it.URI, it.Range
		if it.TargetURI != "" {
			uri, r = it.TargetURI, it.TargetSelectionRange
			if r == nil {
				r = it.TargetRange
			}
		}
		p := uriToPath(uri)
		if p == "" || r == nil {
			continue
		}
		out = append(out, code.Location{Path: p, Range: src.rangeFrom(p, *r)})
	}
	return out, nil
}

func symbolKind(k int) code.SymbolKind {
	switch k {
	case 1, 2, 3, 4:
		return code.SymbolModule
	case 5:
		return code.SymbolClass
	case 6, 9:
		return code.SymbolMethod
	case 7, 8:
		return code.SymbolField
	case 10:
		return code.SymbolEnum
	case 11:
		return code.SymbolInterface
	case 12:
		return code.SymbolFunction
	case 13:
		return code.SymbolVariable
	case 14, 22:
		return code.SymbolConstant
	case 20:
		return code.SymbolKey
	case 23:
		return code.SymbolStruct
	case 26:
		return code.SymbolType
	}
	return code.SymbolUnknown
}

type symbolNode struct {
	Name           string       `json:"name"`
	Detail         string       `json:"detail"`
	Kind           int          `json:"kind"`
	Range          *lspRange    `json:"range"`
	SelectionRange *lspRange    `json:"selectionRange"`
	Children       []symbolNode `json:"children"`
	ContainerName  string       `json:"containerName"`
	Location       *struct {
		URI   string    `json:"uri"`
		Range *lspRange `json:"range"`
	} `json:"location"`
}

func flattenSymbols(nodes []symbolNode, docPath string, src lineSource) []code.Symbol {
	var out []code.Symbol
	var walk func(ns []symbolNode, depth int, container string)
	walk = func(ns []symbolNode, depth int, container string) {
		for _, n := range ns {
			out = append(out, nodeSymbol(n, docPath, src, depth, container))
			if len(n.Children) > 0 {
				walk(n.Children, depth+1, n.Name)
			}
		}
	}
	walk(nodes, 0, "")
	return out
}

func nodeSymbol(n symbolNode, docPath string, src lineSource, depth int, container string) code.Symbol {
	s := code.Symbol{Name: n.Name, Kind: symbolKind(n.Kind), Path: docPath, Depth: depth, Container: container, Detail: n.Detail}
	if n.Location != nil {
		if p := uriToPath(n.Location.URI); p != "" {
			s.Path = p
		}
		if n.ContainerName != "" {
			s.Container = n.ContainerName
		}
		if n.Location.Range != nil {
			s.Range = src.rangeFrom(s.Path, *n.Location.Range)
			s.Select = s.Range
		}
		return s
	}
	if n.Range != nil {
		s.Range = src.rangeFrom(s.Path, *n.Range)
	}
	s.Select = s.Range
	if n.SelectionRange != nil {
		s.Select = src.rangeFrom(s.Path, *n.SelectionRange)
	}
	return s
}

type markedString struct {
	Kind     string `json:"kind"`
	Language string `json:"language"`
	Value    string `json:"value"`
}

func hoverText(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var parts []json.RawMessage
	if strings.HasPrefix(trimmed, "[") {
		if json.Unmarshal(raw, &parts) != nil {
			return ""
		}
	} else {
		parts = []json.RawMessage{raw}
	}
	var texts []string
	for _, part := range parts {
		var s string
		if json.Unmarshal(part, &s) == nil {
			texts = append(texts, stripFences(s))
			continue
		}
		var m markedString
		if json.Unmarshal(part, &m) == nil {
			texts = append(texts, stripFences(m.Value))
		}
	}
	return strings.TrimSpace(strings.Join(texts, "\n"))
}

func stripFences(s string) string {
	lines := splitLines(s)
	kept := lines[:0]
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			continue
		}
		kept = append(kept, l)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

type rawDiagnostic struct {
	Range    lspRange        `json:"range"`
	Severity int             `json:"severity"`
	Message  string          `json:"message"`
	Source   string          `json:"source"`
	Code     json.RawMessage `json:"code"`
}

func diagnosticCode(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

func convertDiagnostics(p string, raws []rawDiagnostic, src lineSource) []code.Diagnostic {
	out := make([]code.Diagnostic, 0, len(raws))
	for _, d := range raws {
		sev := code.Severity(d.Severity)
		if sev < code.SeverityError || sev > code.SeverityHint {
			sev = code.SeverityError
		}
		out = append(out, code.Diagnostic{
			Range: src.rangeFrom(p, d.Range), Severity: sev, Message: d.Message, Source: d.Source, Code: diagnosticCode(d.Code),
		})
	}
	return out
}

var languageIDs = map[string]string{
	"go": "go", "rust": "rust", "python": "python", "python 3": "python", "javascript": "javascript",
	"typescript": "typescript", "tsx": "typescriptreact", "c": "c", "c++": "cpp", "cpp": "cpp", "objective-c": "objective-c",
}

func languageID(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if id, ok := languageIDs[l]; ok {
		return id
	}
	return l
}
