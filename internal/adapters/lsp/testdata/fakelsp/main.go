package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
}

type pos struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type rng struct {
	Start pos `json:"start"`
	End   pos `json:"end"`
}

type location struct {
	URI   string `json:"uri"`
	Range rng    `json:"range"`
}

type server struct {
	out         io.Writer
	outMu       sync.Mutex
	log         *os.File
	mode        string
	links       bool
	incremental bool
	root        string
	docs        map[string]string
	mu          sync.Mutex
}

func main() {
	mode := flag.String("mode", os.Getenv("FAKELSP_MODE"), "")
	logPath := flag.String("log", os.Getenv("FAKELSP_LOG"), "")
	links := flag.Bool("links", os.Getenv("FAKELSP_LINKS") == "1", "")
	incremental := flag.Bool("incremental", false, "")
	flag.Parse()
	s := &server{out: os.Stdout, mode: *mode, links: *links, incremental: *incremental, docs: map[string]string{}}
	if *logPath != "" {
		f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			s.log = f
		}
	}
	r := bufio.NewReader(os.Stdin)
	tp := textproto.NewReader(r)
	for {
		h, err := tp.ReadMIMEHeader()
		if err != nil {
			os.Exit(0)
		}
		n, _ := strconv.Atoi(h.Get("Content-Length"))
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			os.Exit(0)
		}
		var m message
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		s.handle(m)
	}
}

func (s *server) logf(method string) {
	if s.log != nil {
		fmt.Fprintln(s.log, method)
		s.log.Sync()
	}
}

func (s *server) send(v any) {
	body, _ := json.Marshal(v)
	s.outMu.Lock()
	defer s.outMu.Unlock()
	fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func (s *server) reply(id json.RawMessage, result any) {
	s.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (s *server) notify(method string, params any) {
	s.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (s *server) handle(m message) {
	if m.Method != "" {
		s.logf(m.Method)
	}
	switch m.Method {
	case "initialize":
		if s.mode == "hang-init" {
			return
		}
		var p struct {
			RootURI string `json:"rootUri"`
		}
		json.Unmarshal(m.Params, &p)
		s.root = uriPath(p.RootURI)
		s.reply(m.ID, map[string]any{"capabilities": map[string]any{
			"textDocumentSync": syncKind(s.incremental), "definitionProvider": true, "referencesProvider": true, "hoverProvider": true,
			"documentSymbolProvider": true, "workspaceSymbolProvider": true,
		}})
		return
	case "initialized":
		if s.mode == "crash" {
			os.Exit(3)
		}
		if s.mode == "garbage" {
			s.outMu.Lock()
			fmt.Fprint(s.out, "Content-Length: not-a-number\r\n\r\n{}")
			s.outMu.Unlock()
			select {}
		}
		return
	case "shutdown":
		if s.mode == "deaf" {
			return
		}
		s.reply(m.ID, nil)
		return
	case "exit":
		if s.mode == "deaf" {
			return
		}
		os.Exit(0)
	case "textDocument/didOpen", "textDocument/didChange":
		s.store(m)
		return
	case "textDocument/didClose":
		return
	}
	if len(m.ID) == 0 {
		return
	}
	if s.mode == "slow" {
		go func() {
			time.Sleep(30 * time.Second)
			s.answer(m)
		}()
		return
	}
	s.answer(m)
}

func (s *server) store(m message) {
	var p struct {
		TextDocument struct {
			URI  string `json:"uri"`
			Text string `json:"text"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Range *rng   `json:"range"`
			Text  string `json:"text"`
		} `json:"contentChanges"`
	}
	json.Unmarshal(m.Params, &p)
	s.mu.Lock()
	text := p.TextDocument.Text
	if m.Method == "textDocument/didChange" {
		text = s.docs[p.TextDocument.URI]
	}
	for _, c := range p.ContentChanges {
		if c.Range == nil {
			text = c.Text
			continue
		}
		s.logf("range-change")
		text = text[:offset(text, c.Range.Start)] + c.Text + text[offset(text, c.Range.End):]
	}
	s.docs[p.TextDocument.URI] = text
	s.mu.Unlock()
	diags := []map[string]any{}
	for i, line := range strings.Split(text, "\n") {
		if at := strings.Index(line, "FIXME"); at >= 0 {
			c := units(line[:at])
			diags = append(diags, map[string]any{
				"range":    rng{Start: pos{i, c}, End: pos{i, c + 5}},
				"severity": 2, "message": "fake: FIXME found", "source": "fake",
			})
		}
	}
	s.notify("textDocument/publishDiagnostics", map[string]any{"uri": p.TextDocument.URI, "diagnostics": diags})
}

func (s *server) answer(m message) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Position pos    `json:"position"`
		Query    string `json:"query"`
	}
	json.Unmarshal(m.Params, &p)
	switch m.Method {
	case "textDocument/definition":
		name := s.identifier(p.TextDocument.URI, p.Position)
		loc, ok := s.definition(name)
		switch {
		case !ok:
			s.reply(m.ID, nil)
		case s.links:
			s.reply(m.ID, []map[string]any{{
				"targetUri": loc.URI, "targetRange": rng{Start: pos{loc.Range.Start.Line, 0}, End: loc.Range.End},
				"targetSelectionRange": loc.Range,
			}})
		default:
			s.reply(m.ID, loc)
		}
	case "textDocument/references":
		name := s.identifier(p.TextDocument.URI, p.Position)
		s.reply(m.ID, s.references(name))
	case "textDocument/hover":
		name := s.identifier(p.TextDocument.URI, p.Position)
		if name == "" {
			s.reply(m.ID, nil)
			return
		}
		s.reply(m.ID, map[string]any{"contents": map[string]string{"kind": "markdown", "value": "```go\nfake " + name + "\n```\nhover for " + name}})
	case "textDocument/documentSymbol":
		s.reply(m.ID, documentSymbols(s.text(p.TextDocument.URI)))
	case "workspace/symbol":
		s.reply(m.ID, s.workspaceSymbols(p.Query))
	default:
		s.send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "unknown"}})
	}
}

func uriPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	p := u.Path
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return p
}

func fileURI(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1)
	}
	return n
}

func byteAt(line string, u int) int {
	n := 0
	for i, r := range line {
		if n >= u {
			return i
		}
		n += max(utf16.RuneLen(r), 1)
	}
	return len(line)
}

func (s *server) text(uri string) string {
	s.mu.Lock()
	t, ok := s.docs[uri]
	s.mu.Unlock()
	if ok {
		return t
	}
	data, _ := os.ReadFile(uriPath(uri))
	return string(data)
}

func isWord(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func (s *server) identifier(uri string, p pos) string {
	lines := strings.Split(s.text(uri), "\n")
	if p.Line < 0 || p.Line >= len(lines) {
		return ""
	}
	line := lines[p.Line]
	at := byteAt(line, p.Character)
	start, end := at, at
	for start > 0 && isWord(line[start-1]) {
		start--
	}
	for end < len(line) && isWord(line[end]) {
		end++
	}
	return line[start:end]
}

func (s *server) files() []string {
	var out []string
	filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != s.root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		out = append(out, p)
		return nil
	})
	return out
}

func (s *server) definition(name string) (location, bool) {
	if name == "" {
		return location{}, false
	}
	re := regexp.MustCompile(`^\s*(?:pub\s+)?(?:func\s+(?:\([^)]*\)\s*)?|type\s+|def\s+|class\s+|function\s+|fn\s+)(` + regexp.QuoteMeta(name) + `)\b`)
	for _, f := range s.files() {
		for i, line := range strings.Split(s.text(fileURI(f)), "\n") {
			if m := re.FindStringSubmatchIndex(line); m != nil {
				c := units(line[:m[2]])
				return location{URI: fileURI(f), Range: rng{Start: pos{i, c}, End: pos{i, c + units(name)}}}, true
			}
		}
	}
	return location{}, false
}

func (s *server) references(name string) []location {
	out := []location{}
	if name == "" {
		return out
	}
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for _, f := range s.files() {
		for i, line := range strings.Split(s.text(fileURI(f)), "\n") {
			for _, m := range re.FindAllStringIndex(line, -1) {
				c := units(line[:m[0]])
				out = append(out, location{URI: fileURI(f), Range: rng{Start: pos{i, c}, End: pos{i, c + units(name)}}})
			}
		}
	}
	return out
}

type docSymbol struct {
	Name           string      `json:"name"`
	Kind           int         `json:"kind"`
	Range          rng         `json:"range"`
	SelectionRange rng         `json:"selectionRange"`
	Children       []docSymbol `json:"children,omitempty"`
}

var declRe = regexp.MustCompile(`^(func|type)\s+(?:\(\s*\w+\s+\*?(\w+)\s*\)\s*)?(\w+)`)

func documentSymbols(text string) []docSymbol {
	var top []docSymbol
	index := map[string]int{}
	type pending struct {
		recv string
		sym  docSymbol
	}
	var methods []pending
	for i, line := range strings.Split(text, "\n") {
		m := declRe.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		name := line[m[6]:m[7]]
		sel := rng{Start: pos{i, units(line[:m[6]])}, End: pos{i, units(line[:m[7]])}}
		sym := docSymbol{Name: name, Range: rng{Start: pos{i, 0}, End: pos{i, units(line)}}, SelectionRange: sel}
		switch {
		case line[m[2]:m[3]] == "type":
			sym.Kind = 23
			index[name] = len(top)
			top = append(top, sym)
		case m[4] >= 0:
			sym.Kind = 6
			methods = append(methods, pending{recv: line[m[4]:m[5]], sym: sym})
		default:
			sym.Kind = 12
			top = append(top, sym)
		}
	}
	for _, p := range methods {
		if j, ok := index[p.recv]; ok {
			top[j].Children = append(top[j].Children, p.sym)
			continue
		}
		top = append(top, p.sym)
	}
	if top == nil {
		top = []docSymbol{}
	}
	return top
}

func (s *server) workspaceSymbols(query string) []map[string]any {
	out := []map[string]any{}
	for _, f := range s.files() {
		for i, line := range strings.Split(s.text(fileURI(f)), "\n") {
			m := declRe.FindStringSubmatchIndex(line)
			if m == nil {
				continue
			}
			name := line[m[6]:m[7]]
			if !strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
				continue
			}
			kind := 12
			if line[m[2]:m[3]] == "type" {
				kind = 23
			}
			c := units(line[:m[6]])
			out = append(out, map[string]any{
				"name": name, "kind": kind,
				"location": location{URI: fileURI(f), Range: rng{Start: pos{i, c}, End: pos{i, c + units(name)}}},
			})
		}
	}
	return out
}

func syncKind(incremental bool) int {
	if incremental {
		return 2
	}
	return 1
}

func offset(text string, p pos) int {
	at := 0
	for i := 0; i < p.Line; i++ {
		nl := strings.IndexByte(text[at:], '\n')
		if nl < 0 {
			return len(text)
		}
		at += nl + 1
	}
	return min(at+p.Character, len(text))
}
