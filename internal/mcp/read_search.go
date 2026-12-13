package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/vault"
)

type searchHit struct {
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

type searchMatch struct {
	Path      string      `json:"path"`
	Title     string      `json:"title"`
	Match     string      `json:"match"`
	Line      int         `json:"line,omitempty"`
	Snippet   string      `json:"snippet,omitempty"`
	Hits      []searchHit `json:"hits,omitempty"`
	TotalHits int         `json:"total_hits,omitempty"`
}

type searchOutput struct {
	Query     string        `json:"query"`
	Results   []searchMatch `json:"results"`
	Truncated bool          `json:"truncated"`
}

const searchHitsPerNote = 3

func (r *reader) searchNotesTool() Tool {
	return Tool{
		Name:  "search_notes",
		Title: "Search notes",
		Description: "Search the notes folder the way MDO's Find Anything does: full text in note bodies and headings, plus note titles, file names and aliases. " +
			"Words must all appear; quote a phrase with \"...\"; tag:name and path:part narrow the search. Lines are 1-based.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "query": {"type": "string", "minLength": 1, "description": "Words to find. Supports \"exact phrase\", tag:name and path:part."},
    "limit": {"type": "integer", "minimum": 1, "maximum": 100, "default": 20, "description": "Most notes to return."}
  },
  "required": ["query"],
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "query": {"type": "string"},
    "results": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "path": {"type": "string", "description": "Vault-relative path."},
        "title": {"type": "string"},
        "match": {"type": "string", "enum": ["text", "title", "path", "alias"]},
        "line": {"type": "integer", "description": "1-based line of the best text hit."},
        "snippet": {"type": "string"},
        "hits": {"type": "array", "items": {"type": "object", "properties": {"line": {"type": "integer"}, "snippet": {"type": "string"}}, "required": ["line", "snippet"]}},
        "total_hits": {"type": "integer", "description": "Matching lines in the note, including ones not shown."}
      },
      "required": ["path", "title", "match"]
    }},
    "truncated": {"type": "boolean", "description": "True when more notes matched than the limit."}
  },
  "required": ["query", "results", "truncated"]
}`),
		Annotations: readOnly("Search notes"),
		Call:        r.searchNotes,
	}
}

const (
	defaultSearchLimit   = 20
	maxSearchLimit       = 100
	nameSearchMultiplier = 4
)

var matchFieldNames = map[vault.MatchField]string{
	vault.MatchPath:  "path",
	vault.MatchTitle: "title",
	vault.MatchAlias: "alias",
}

func (r *reader) searchNotes(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return Fail("Give a query to search for."), nil
	}
	limit := clampLimit(in.Limit, defaultSearchLimit, maxSearchLimit)
	if err := r.fresh(ctx); err != nil {
		return Result{}, err
	}
	v := r.env.Workspace.Vault()
	vis := newIndexed(r.env)
	shows := func(p string) bool {
		text, ok := v.Text(p)
		return ok && vis.shows(p, text)
	}
	out := searchOutput{Query: query, Results: []searchMatch{}}
	seen := map[string]bool{}
	add := func(m searchMatch, abs string) bool {
		if seen[abs] {
			return true
		}
		if len(out.Results) == limit {
			out.Truncated = true
			return false
		}
		seen[abs] = true
		out.Results = append(out.Results, m)
		return true
	}
	for _, res := range v.Search(query, vault.SearchOptions{Limit: math.MaxInt32, MaxHitsPerNote: searchHitsPerNote}) {
		if !shows(res.Path) {
			continue
		}
		if !add(r.searchMatchFromResult(res), res.Path) {
			break
		}
	}
	if !out.Truncated {
		for _, nm := range v.FindNotes(query, limit*nameSearchMultiplier) {
			if seen[nm.Path] || !shows(nm.Path) {
				continue
			}
			if !add(searchMatch{Path: r.rel(nm.Path), Title: nm.Title, Match: matchFieldNames[nm.Field]}, nm.Path) {
				break
			}
		}
	}
	return structured(out)
}

func (r *reader) searchMatchFromResult(res vault.SearchResult) searchMatch {
	m := searchMatch{Path: r.rel(res.Path), Title: res.Title, Match: "title", TotalHits: res.TotalHits}
	for _, h := range res.Hits {
		at := 0
		if len(h.Ranges) > 0 {
			at = h.Ranges[0].Start
		}
		m.Hits = append(m.Hits, searchHit{Line: line1(h.Line), Snippet: snippet(h.Text, at)})
	}
	if len(m.Hits) > 0 {
		m.Match, m.Line, m.Snippet = "text", m.Hits[0].Line, m.Hits[0].Snippet
	}
	return m
}

type listEntry struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Title string `json:"title,omitempty"`
}

type listOutput struct {
	Folder     string      `json:"folder"`
	Entries    []listEntry `json:"entries"`
	Total      int         `json:"total"`
	NextCursor string      `json:"next_cursor,omitempty"`
	Truncated  bool        `json:"truncated"`
}

func (r *reader) listNotesTool() Tool {
	return Tool{
		Name:  "list_notes",
		Title: "List notes",
		Description: "List the notes, other files and folders directly inside a folder of the notes folder, folders first, in the order MDO's file tree shows them. " +
			"Ignored and hidden files are left out the same way MDO leaves them out. Page with cursor.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "folder": {"type": "string", "default": "", "description": "Vault-relative folder; empty for the top level."},
    "limit": {"type": "integer", "minimum": 1, "maximum": 1000, "default": 200},
    "cursor": {"type": "string", "description": "next_cursor from a previous call."}
  },
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "folder": {"type": "string"},
    "entries": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "path": {"type": "string"},
        "name": {"type": "string"},
        "type": {"type": "string", "enum": ["folder", "note", "file"]},
        "title": {"type": "string"}
      },
      "required": ["path", "name", "type"]
    }},
    "total": {"type": "integer"},
    "next_cursor": {"type": "string"},
    "truncated": {"type": "boolean"}
  },
  "required": ["folder", "entries", "total", "truncated"]
}`),
		Annotations: readOnly("List notes"),
		Call:        r.listNotes,
	}
}

func (r *reader) listNotes(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Folder string `json:"folder"`
		Limit  int    `json:"limit"`
		Cursor string `json:"cursor"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	limit := clampLimit(in.Limit, 200, 1000)
	offset := 0
	if in.Cursor != "" {
		n, err := strconv.Atoi(in.Cursor)
		if err != nil || n < 0 {
			return Fail("That cursor is not one list_notes gave out."), nil
		}
		offset = n
	}
	dir, err := VaultPath(r.env, in.Folder)
	if err != nil {
		return refusedOr(err)
	}
	entries, err := r.env.Workspace.List(dir)
	if err != nil {
		return Fail(fmt.Sprintf("%s is not a folder in the notes folder.", strings.TrimSpace(in.Folder))), nil
	}
	if err := r.fresh(ctx); err != nil {
		return Result{}, err
	}
	v := r.env.Workspace.Vault()
	var all []listEntry
	for _, e := range entries {
		rel := r.rel(e.Path)
		if _, err := VaultPath(r.env, rel); err != nil {
			continue
		}
		item := listEntry{Path: rel, Name: e.Name, Type: "file"}
		switch {
		case e.IsDir:
			item.Type = "folder"
		case vault.IsNote(e.Name):
			item.Type = "note"
			if info, ok := v.Note(e.Path); ok && info.Title != strings.TrimSuffix(e.Name, e.Name[len(e.Name)-3:]) {
				item.Title = info.Title
			}
		}
		all = append(all, item)
	}
	out := listOutput{Folder: r.rel(dir), Entries: []listEntry{}, Total: len(all)}
	if dir == r.env.Workspace.Root() {
		out.Folder = ""
	}
	if offset < len(all) {
		end := min(len(all), offset+limit)
		out.Entries = all[offset:end]
		if end < len(all) {
			out.NextCursor, out.Truncated = strconv.Itoa(end), true
		}
	}
	return structured(out)
}

type openTask struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Line  int    `json:"line"`
	Text  string `json:"text"`
	Task  string `json:"task"`
}

func taskText(line string) string {
	if t, ok := parseTask(line); ok {
		return t.text
	}
	return strings.TrimSpace(line)
}

type tasksOutput struct {
	Tasks     []openTask `json:"tasks"`
	Total     int        `json:"total"`
	Truncated bool       `json:"truncated"`
}

func (r *reader) openTasksTool() Tool {
	return Tool{
		Name:        "open_tasks",
		Title:       "Open tasks",
		Description: "List unchecked tasks (- [ ] ...) across notes, the same ones MDO's task:open search finds, ordered by note path then line. Lines are 1-based.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "folder": {"type": "string", "default": "", "description": "Only notes inside this vault-relative folder."},
    "limit": {"type": "integer", "minimum": 1, "maximum": 1000, "default": 100}
  },
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "tasks": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "path": {"type": "string"},
        "title": {"type": "string"},
        "line": {"type": "integer"},
        "text": {"type": "string", "description": "The whole line."},
        "task": {"type": "string", "description": "The task text without its checkbox."}
      },
      "required": ["path", "title", "line", "text", "task"]
    }},
    "total": {"type": "integer", "description": "All open tasks found, including ones past the limit."},
    "truncated": {"type": "boolean"}
  },
  "required": ["tasks", "total", "truncated"]
}`),
		Annotations: readOnly("Open tasks"),
		Call:        r.openTasks,
	}
}

func (r *reader) openTasks(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Folder string `json:"folder"`
		Limit  int    `json:"limit"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	limit := clampLimit(in.Limit, 100, 1000)
	dir, err := VaultPath(r.env, in.Folder)
	if err != nil {
		return refusedOr(err)
	}
	prefix := strings.TrimSuffix(dir, "/") + "/"
	if err := r.fresh(ctx); err != nil {
		return Result{}, err
	}
	v := r.env.Workspace.Vault()
	vis := newIndexed(r.env)
	var all []openTask
	for _, res := range v.Search("task:open", vault.SearchOptions{Limit: math.MaxInt32, MaxHitsPerNote: -1}) {
		if !strings.HasPrefix(res.Path, prefix) {
			continue
		}
		if text, ok := v.Text(res.Path); !ok || !vis.shows(res.Path, text) {
			continue
		}
		for _, h := range res.Hits {
			line := strings.TrimSpace(h.Text)
			text, _ := clip(line, 1000)
			all = append(all, openTask{Path: r.rel(res.Path), Title: res.Title, Line: line1(h.Line), Text: text, Task: taskText(line)})
		}
	}
	slices.SortFunc(all, func(a, b openTask) int { return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line)) })
	out := tasksOutput{Tasks: all, Total: len(all)}
	if len(all) > limit {
		out.Tasks, out.Truncated = all[:limit], true
	}
	if out.Tasks == nil {
		out.Tasks = []openTask{}
	}
	return structured(out)
}
