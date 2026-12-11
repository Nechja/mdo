package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"mdoffice/internal/core/embed"
	"mdoffice/internal/core/mdlink"
)

type noteOutput struct {
	Path        string   `json:"path"`
	Text        string   `json:"text"`
	ContentHash string   `json:"content_hash"`
	Mtime       string   `json:"mtime"`
	Bytes       int      `json:"bytes"`
	Title       string   `json:"title,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Heading     string   `json:"heading,omitempty"`
	Line        int      `json:"line,omitempty"`
	EndLine     int      `json:"end_line,omitempty"`
	Truncated   bool     `json:"truncated"`
}

func (r *reader) readNoteTool() Tool {
	return Tool{
		Name:  "read_note",
		Title: "Read a note",
		Description: "Read a note's text, or only the section under one heading (up to the next heading of the same or higher level). " +
			"Returns content_hash and mtime of the whole file for checked writes later, and the front matter title and tags when present.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string", "minLength": 1, "description": "Vault-relative path, e.g. projects/plan.md."},
    "heading": {"type": "string", "description": "Heading text or its slug; returns only that section."}
  },
  "required": ["path"],
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string"},
    "text": {"type": "string"},
    "content_hash": {"type": "string", "description": "sha256: plus hex of the file's bytes on disk."},
    "mtime": {"type": "string", "format": "date-time"},
    "bytes": {"type": "integer", "description": "Size of the file on disk."},
    "title": {"type": "string", "description": "Front matter title."},
    "tags": {"type": "array", "items": {"type": "string"}},
    "heading": {"type": "string"},
    "line": {"type": "integer", "description": "1-based first line of the section."},
    "end_line": {"type": "integer", "description": "1-based last line of the section."},
    "truncated": {"type": "boolean", "description": "True when text was cut to stay under 256 KiB."}
  },
  "required": ["path", "text", "content_hash", "mtime", "bytes", "truncated"]
}`),
		Annotations: readOnly("Read a note"),
		Call:        r.readNote,
	}
}

func (r *reader) readNote(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Path    string `json:"path"`
		Heading string `json:"heading"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	n, err := r.open(in.Path)
	if err != nil {
		return refusedOr(err)
	}
	out := noteOutput{Path: n.rel, Text: n.text, ContentHash: ContentHash(n.raw), Mtime: stamp(n.info.ModTime()), Bytes: len(n.raw)}
	if fm, ok := mdlink.ParseFrontMatter(normalized(n.text)); ok && fm.Present {
		out.Title, out.Tags = fm.Title, fm.Tags
	}
	if want := strings.TrimSpace(in.Heading); want != "" {
		text := normalized(n.text)
		h, ok := findHeading(mdlink.Parse(text).Headings, want)
		if !ok {
			return Fail(fmt.Sprintf("%s has no heading %q; note_outline lists its headings.", n.rel, want)), nil
		}
		lines, err := embed.Section(text, h.Line)
		if err != nil {
			return Fail(fmt.Sprintf("%s has no heading %q.", n.rel, want)), nil
		}
		out.Heading, out.Line = h.Text, line1(h.Line)
		out.EndLine = sectionEnd(mdlink.Parse(text).Headings, h, strings.Count(strings.TrimSuffix(text, "\n"), "\n")+1)
		out.Text = strings.Join(lines, "\n") + "\n"
	}
	out.Text, out.Truncated = clip(out.Text, maxNoteText)
	return structured(out)
}

func findHeading(headings []mdlink.Heading, want string) (mdlink.Heading, bool) {
	if found := matchingHeadings(headings, want); len(found) > 0 {
		return found[0], true
	}
	return mdlink.Heading{}, false
}

type outlineHeading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Slug  string `json:"slug"`
	Line  int    `json:"line"`
}

type outlineOutput struct {
	Path      string           `json:"path"`
	Headings  []outlineHeading `json:"headings"`
	Truncated bool             `json:"truncated"`
}

const maxHeadings = 1000

func (r *reader) noteOutlineTool() Tool {
	return Tool{
		Name:        "note_outline",
		Title:       "Note outline",
		Description: "List a note's headings in order with their level (1-6), text, slug for #links, and 1-based line.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string", "minLength": 1, "description": "Vault-relative path."}
  },
  "required": ["path"],
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string"},
    "headings": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "level": {"type": "integer", "minimum": 1, "maximum": 6},
        "text": {"type": "string"},
        "slug": {"type": "string"},
        "line": {"type": "integer"}
      },
      "required": ["level", "text", "slug", "line"]
    }},
    "truncated": {"type": "boolean"}
  },
  "required": ["path", "headings", "truncated"]
}`),
		Annotations: readOnly("Note outline"),
		Call:        r.noteOutline,
	}
}

func (r *reader) noteOutline(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Path string `json:"path"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	n, err := r.open(in.Path)
	if err != nil {
		return refusedOr(err)
	}
	out := outlineOutput{Path: n.rel, Headings: []outlineHeading{}}
	for _, h := range mdlink.Parse(normalized(n.text)).Headings {
		if len(out.Headings) == maxHeadings {
			out.Truncated = true
			break
		}
		out.Headings = append(out.Headings, outlineHeading{Level: h.Level, Text: h.Text, Slug: h.Slug, Line: line1(h.Line)})
	}
	return structured(out)
}

type outLink struct {
	Kind          string `json:"kind"`
	Target        string `json:"target"`
	Heading       string `json:"heading,omitempty"`
	Text          string `json:"text,omitempty"`
	Line          int    `json:"line"`
	Embed         bool   `json:"embed,omitempty"`
	External      bool   `json:"external"`
	Resolved      bool   `json:"resolved"`
	Path          string `json:"path,omitempty"`
	TargetLine    int    `json:"target_line,omitempty"`
	AnchorMissing bool   `json:"anchor_missing,omitempty"`
	Asset         bool   `json:"asset,omitempty"`
	CreatePath    string `json:"create_path,omitempty"`
}

type backLink struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Line    int    `json:"line"`
	Context string `json:"context"`
}

type linksOutput struct {
	Path      string     `json:"path"`
	Outgoing  []outLink  `json:"outgoing"`
	Backlinks []backLink `json:"backlinks"`
	Truncated bool       `json:"truncated"`
}

func (r *reader) linksTool() Tool {
	return Tool{
		Name:  "links",
		Title: "Links and backlinks",
		Description: "List a note's outgoing [[wiki]] and [markdown](links) with where MDO resolves each one, and its backlinks: other notes that link to it (linked mentions). " +
			"Resolution follows the app's rules (relative paths, note names, aliases, #heading and ^block anchors). Lines are 1-based.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string", "minLength": 1, "description": "Vault-relative path of a note."}
  },
  "required": ["path"],
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string"},
    "outgoing": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "kind": {"type": "string", "enum": ["wiki", "markdown"]},
        "target": {"type": "string"},
        "heading": {"type": "string"},
        "text": {"type": "string"},
        "line": {"type": "integer"},
        "embed": {"type": "boolean"},
        "external": {"type": "boolean"},
        "resolved": {"type": "boolean"},
        "path": {"type": "string", "description": "Vault-relative note the link resolves to."},
        "target_line": {"type": "integer", "description": "1-based line of the anchor in the target."},
        "anchor_missing": {"type": "boolean"},
        "asset": {"type": "boolean"},
        "create_path": {"type": "string", "description": "Where following an unresolved link would create the note."}
      },
      "required": ["kind", "target", "line", "external", "resolved"]
    }},
    "backlinks": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "path": {"type": "string"},
        "title": {"type": "string"},
        "line": {"type": "integer"},
        "context": {"type": "string"}
      },
      "required": ["path", "title", "line", "context"]
    }},
    "truncated": {"type": "boolean"}
  },
  "required": ["path", "outgoing", "backlinks", "truncated"]
}`),
		Annotations: readOnly("Links and backlinks"),
		Call:        r.links,
	}
}

func (r *reader) links(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Path string `json:"path"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	n, err := r.open(in.Path)
	if err != nil {
		return refusedOr(err)
	}
	if err := r.fresh(ctx); err != nil {
		return Result{}, err
	}
	v := r.env.Workspace.Vault()
	vis := newIndexed(r.env)
	if _, ok := v.Note(n.abs); !ok || !vis.allowed(n.abs) {
		return Fail(fmt.Sprintf("%s is not a note MDO indexes, so it has no links to show.", n.rel)), nil
	}
	out := linksOutput{Path: n.rel, Outgoing: []outLink{}, Backlinks: []backLink{}}
	for _, o := range v.Outgoing(n.abs) {
		l := o.Link
		kind := map[mdlink.Kind]string{mdlink.Wiki: "wiki", mdlink.Markdown: "markdown"}[l.Kind]
		if kind == "" {
			continue
		}
		if len(out.Outgoing) == maxListedLinks {
			out.Truncated = true
			break
		}
		item := outLink{Kind: kind, Target: l.Target, Heading: l.Heading, Text: l.Text, Line: line1(l.Line), Embed: l.Embed, External: l.External,
			Resolved: o.Target.Resolved, AnchorMissing: o.Target.AnchorMissing, Asset: o.Target.Asset}
		if o.Target.Resolved && vis.allowed(o.Target.Path) {
			item.Path = r.rel(o.Target.Path)
			if l.Heading != "" || l.BlockID != "" {
				item.TargetLine = line1(o.Target.Line)
			}
		}
		if o.Target.CreatePath != "" {
			item.CreatePath = r.rel(o.Target.CreatePath)
		}
		out.Outgoing = append(out.Outgoing, item)
	}
	for _, b := range v.Backlinks(n.abs) {
		text, ok := v.Text(b.Source)
		if !ok || !vis.shows(b.Source, text) {
			continue
		}
		if len(out.Backlinks) == maxListedLinks {
			out.Truncated = true
			break
		}
		out.Backlinks = append(out.Backlinks, backLink{Path: r.rel(b.Source), Title: b.SourceTitle, Line: line1(b.Line), Context: snippet(b.Context, b.Start)})
	}
	return structured(out)
}
