package mcp

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxNoteText    = 256 << 10
	maxSnippet     = 200
	maxListedLinks = 500
)

type reader struct {
	env     *Env
	mu      sync.Mutex
	scanned bool
}

func ReadTools(env *Env) []Tool {
	r := &reader{env: env}
	return []Tool{
		r.searchNotesTool(),
		r.listNotesTool(),
		r.readNoteTool(),
		r.noteOutlineTool(),
		r.linksTool(),
		r.openTasksTool(),
		r.dailyNoteTool(),
		r.tableValuesTool(),
		r.noteHistoryTool(),
	}
}

func readOnly(title string) Annotations {
	return Annotations{Title: title, ReadOnlyHint: true, IdempotentHint: true}
}

func (r *reader) fresh(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.scanned {
		if err := r.env.Workspace.ScanVault(ctx); err != nil {
			return err
		}
		r.scanned = true
		return nil
	}
	_, err := r.env.Workspace.VaultRefresher()(ctx)
	return err
}

func clampLimit(n, def, most int) int {
	if n <= 0 {
		return def
	}
	return min(n, most)
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func normalized(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}

func clip(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

func snippet(line string, at int) string {
	line = strings.TrimSpace(line)
	if len(line) <= maxSnippet {
		return line
	}
	start := max(0, min(at-maxSnippet/3, len(line)-maxSnippet))
	for start > 0 && !utf8.RuneStart(line[start]) {
		start--
	}
	out, _ := clip(line[start:], maxSnippet)
	if start > 0 {
		out = "…" + out
	}
	if start+len(out) < len(line) {
		out += "…"
	}
	return out
}

func (r *reader) open(p string) (noteFile, error) { return openNote(r.env, p) }

func (r *reader) rel(abs string) string { return r.env.Workspace.Rel(abs) }

func line1(zeroBased int) int { return zeroBased + 1 }
