package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mdoffice/internal/core/history"
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugins/daily"
)

type dailyOutput struct {
	Date        string `json:"date"`
	Path        string `json:"path"`
	Exists      bool   `json:"exists"`
	Text        string `json:"text,omitempty"`
	ContentHash string `json:"content_hash,omitempty"`
	Mtime       string `json:"mtime,omitempty"`
	Truncated   bool   `json:"truncated"`
}

func (r *reader) dailyNoteTool() Tool {
	return Tool{
		Name:  "daily_note",
		Title: "Daily note",
		Description: "Find the daily note for a date (default today) using this folder's Daily Notes settings (folder and file name format), the way MDO's Open Today's Note finds it. " +
			"Never creates anything: when the note does not exist yet, exists is false and path is where MDO would create it.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "date": {"type": "string", "pattern": "^\\d{4}-\\d{2}-\\d{2}$", "description": "YYYY-MM-DD; default today."}
  },
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "date": {"type": "string"},
    "path": {"type": "string"},
    "exists": {"type": "boolean"},
    "text": {"type": "string"},
    "content_hash": {"type": "string"},
    "mtime": {"type": "string", "format": "date-time"},
    "truncated": {"type": "boolean"}
  },
  "required": ["date", "path", "exists", "truncated"]
}`),
		Annotations: readOnly("Daily note"),
		Call:        r.dailyNote,
	}
}

func (r *reader) dailyNote(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Date string `json:"date"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	day := time.Now()
	if s := strings.TrimSpace(in.Date); s != "" {
		parsed, err := time.ParseInLocation("2006-01-02", s, time.Local)
		if err != nil {
			return Fail(fmt.Sprintf("%q is not a date in the form YYYY-MM-DD.", s)), nil
		}
		day = parsed
	}
	note := daily.NoteFor(dailyHost{env: r.env}, day)
	if note.Elsewhere {
		return refusedOr(awayFromCode(note))
	}
	rel := r.rel(note.File)
	if rel == note.File {
		return Fail("The daily notes folder setting points outside the notes folder."), nil
	}
	out := dailyOutput{Date: day.Format("2006-01-02"), Path: rel}
	if !note.Exists {
		res, err := structured(out)
		res.Content = []Content{{Type: "text", Text: fmt.Sprintf("There is no daily note for %s yet; MDO would create it at %s.", out.Date, rel)}, res.Content[0]}
		return res, err
	}
	n, err := r.open(rel)
	if err != nil {
		return refusedOr(err)
	}
	out.Exists, out.ContentHash, out.Mtime = true, ContentHash(n.raw), stamp(n.info.ModTime())
	out.Text, out.Truncated = clip(n.text, maxNoteText)
	return structured(out)
}

type tableFormula struct {
	Cell    string `json:"cell"`
	Formula string `json:"formula"`
	Value   string `json:"value"`
	Error   string `json:"error,omitempty"`
}

type tableOutput struct {
	Path       string         `json:"path"`
	Tables     int            `json:"tables"`
	TableIndex int            `json:"table_index"`
	Name       string         `json:"name,omitempty"`
	Line       int            `json:"line"`
	Columns    int            `json:"columns"`
	Rows       [][]string     `json:"rows"`
	Formulas   []tableFormula `json:"formulas"`
	Truncated  bool           `json:"truncated"`
}

const maxTableRows = 500

func (r *reader) tableValuesTool() Tool {
	return Tool{
		Name:  "table_values",
		Title: "Table values",
		Description: "Read a markdown table with its formulas (=SUM(B2:B4) and so on) evaluated by MDO's sheet engine, giving the same values the app shows. " +
			"rows[0] is the header row; cells are named A1-style with row 1 as the header. table_index counts every table in the note from 0, in order.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string", "minLength": 1, "description": "Vault-relative path."},
    "table_index": {"type": "integer", "minimum": 0, "default": 0}
  },
  "required": ["path"],
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string"},
    "tables": {"type": "integer", "description": "How many tables the note has."},
    "table_index": {"type": "integer"},
    "name": {"type": "string", "description": "Sheet name from a <!-- sheet: name --> comment."},
    "line": {"type": "integer", "description": "1-based line of the header row."},
    "columns": {"type": "integer"},
    "rows": {"type": "array", "items": {"type": "array", "items": {"type": "string"}}},
    "formulas": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "cell": {"type": "string"},
        "formula": {"type": "string"},
        "value": {"type": "string"},
        "error": {"type": "string"}
      },
      "required": ["cell", "formula", "value"]
    }},
    "truncated": {"type": "boolean"}
  },
  "required": ["path", "tables", "table_index", "line", "columns", "rows", "formulas", "truncated"]
}`),
		Annotations: readOnly("Table values"),
		Call:        r.tableValues,
	}
}

func (r *reader) mathDecimals() int {
	decimals := sheet.DefaultMaxDecimals
	if p, ok := r.env.Workspace.Settings().Plugins["mathlines"]; ok {
		switch v := p.Options["max_decimals"].(type) {
		case int:
			decimals = v
		case int64:
			decimals = int(v)
		case float64:
			decimals = int(v)
		}
	}
	return min(max(0, decimals), 10)
}

func (r *reader) tableValues(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Path       string `json:"path"`
		TableIndex int    `json:"table_index"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	n, err := r.open(in.Path)
	if err != nil {
		return refusedOr(err)
	}
	lines := strings.Split(strings.TrimSuffix(normalized(n.text), "\n"), "\n")
	numbers := sheet.DocumentNumbers(lines, locale.FromEnv(os.Getenv, "LC_NUMERIC"))
	book := sheet.ParseDocument(lines, sheet.WithClock(time.Now), sheet.WithMaxDecimals(r.mathDecimals()), sheet.WithNumbers(numbers))
	if book.Tables() == 0 {
		return Fail(fmt.Sprintf("%s has no tables.", n.rel)), nil
	}
	if in.TableIndex < 0 || in.TableIndex >= book.Tables() {
		return Fail(fmt.Sprintf("%s has %d tables; table_index goes from 0 to %d.", n.rel, book.Tables(), book.Tables()-1)), nil
	}
	sh, span := book.Sheet(in.TableIndex), book.Span(in.TableIndex)
	out := tableOutput{Path: n.rel, Tables: book.Tables(), TableIndex: in.TableIndex, Name: sh.Name(), Line: line1(span.First), Columns: sh.Columns(), Rows: [][]string{}, Formulas: []tableFormula{}}
	rows := sh.Rows()
	if rows > maxTableRows {
		rows, out.Truncated = maxTableRows, true
	}
	for row := range rows {
		cells := make([]string, sh.Columns())
		for col := range cells {
			ref := sheet.Ref{Col: col, Row: row}
			cells[col] = strings.ReplaceAll(sh.Display(ref), `\|`, "|")
			if sh.IsFormula(ref) {
				f := tableFormula{Cell: ref.String(), Formula: strings.ReplaceAll(sh.Text(ref), `\|`, "|"), Value: cells[col]}
				if fe, bad := sh.FormulaError(ref); bad {
					f.Error = fe.Message
				}
				out.Formulas = append(out.Formulas, f)
			}
		}
		out.Rows = append(out.Rows, cells)
	}
	return structured(out)
}

type versionInfo struct {
	ID     string `json:"id"`
	Time   string `json:"time"`
	Reason string `json:"reason"`
	Note   string `json:"note"`
	Size   int64  `json:"size"`
}

type versionText struct {
	versionInfo
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

type historyOutput struct {
	Path      string        `json:"path"`
	Versions  []versionInfo `json:"versions"`
	Total     int           `json:"total"`
	Truncated bool          `json:"truncated"`
	Version   *versionText  `json:"version,omitempty"`
}

const maxVersions = 100

func (r *reader) noteHistoryTool() Tool {
	return Tool{
		Name:  "note_history",
		Title: "Note history",
		Description: "List the versions MDO's Local History kept of a note (newest first, with id, time and why it was kept). " +
			"Pass version_id to also get that version's text.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string", "minLength": 1, "description": "Vault-relative path."},
    "version_id": {"type": "string", "description": "id from a previous note_history listing."}
  },
  "required": ["path"],
  "additionalProperties": false
}`),
		OutputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type": "string"},
    "versions": {"type": "array", "items": {
      "type": "object",
      "properties": {
        "id": {"type": "string"},
        "time": {"type": "string", "format": "date-time"},
        "reason": {"type": "string"},
        "note": {"type": "string", "description": "Readable reason."},
        "size": {"type": "integer"}
      },
      "required": ["id", "time", "reason", "note", "size"]
    }},
    "total": {"type": "integer"},
    "truncated": {"type": "boolean", "description": "True when only the newest 100 versions are listed."},
    "version": {
      "type": "object",
      "properties": {
        "id": {"type": "string"},
        "time": {"type": "string", "format": "date-time"},
        "reason": {"type": "string"},
        "note": {"type": "string"},
        "size": {"type": "integer"},
        "text": {"type": "string"},
        "truncated": {"type": "boolean"}
      },
      "required": ["id", "time", "reason", "note", "size", "text", "truncated"]
    }
  },
  "required": ["path", "versions", "total", "truncated"]
}`),
		Annotations: readOnly("Note history"),
		Call:        r.noteHistory,
	}
}

func describeVersion(v history.Version) versionInfo {
	return versionInfo{ID: v.ID, Time: stamp(v.At), Reason: string(v.Reason), Note: v.Reason.Note(), Size: v.Size}
}

func (r *reader) noteHistory(ctx context.Context, args json.RawMessage) (Result, error) {
	var in struct {
		Path      string `json:"path"`
		VersionID string `json:"version_id"`
	}
	if err := decodeArgs(args, &in); err != nil {
		return refusedOr(err)
	}
	abs, err := VaultPath(r.env, in.Path)
	if err != nil {
		return refusedOr(err)
	}
	if !r.env.Workspace.HasHistory() {
		return Fail("Local History is not available for this folder."), nil
	}
	versions := slices.Clone(r.env.Workspace.Versions(abs))
	slices.SortStableFunc(versions, func(a, b history.Version) int { return b.At.Compare(a.At) })
	out := historyOutput{Path: r.rel(abs), Versions: []versionInfo{}, Total: len(versions)}
	for i, v := range versions {
		if i == maxVersions {
			out.Truncated = true
			break
		}
		out.Versions = append(out.Versions, describeVersion(v))
	}
	if id := strings.TrimSpace(in.VersionID); id != "" {
		i := slices.IndexFunc(versions, func(v history.Version) bool { return v.ID == id })
		if i < 0 {
			return Fail(fmt.Sprintf("%s has no kept version %q; list its versions without version_id.", out.Path, id)), nil
		}
		data, err := r.env.Workspace.ReadVersion(abs, versions[i])
		if err != nil {
			return Fail(fmt.Sprintf("Version %s of %s could not be read: %v.", id, out.Path, err)), nil
		}
		if err := Readable(r.env, abs, data); err != nil {
			return refusedOr(err)
		}
		if !utf8.Valid(data) {
			return Fail(fmt.Sprintf("Version %s of %s does not look like UTF-8 text.", id, out.Path)), nil
		}
		text, cut := clip(string(data), maxNoteText)
		out.Version = &versionText{versionInfo: describeVersion(versions[i]), Text: text, Truncated: cut}
	}
	return structured(out)
}
