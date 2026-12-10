package git

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	commitKind      = "git-commit\x00"
	patchKeyOrder   = 60
	maxPatchHighlit = 5000
)

type patchDoc struct {
	version uint64
	lines   []string
	files   []gitstate.PatchFile
	code    map[int][]markdown.Span
	sign    map[int]byte
}

func isPatchLanguage(lang string) bool {
	switch strings.ToLower(lang) {
	case "diff", "patch", "udiff":
		return true
	}
	return false
}

func (p *Plugin) gitPatch(d plugin.Document) bool {
	if d == nil {
		return false
	}
	if _, ok := p.diffTabs[d.ID()]; ok {
		return true
	}
	return strings.HasPrefix(p.h.VirtualKey(d), commitKind)
}

func (p *Plugin) isPatch(d plugin.Document) bool {
	return d != nil && (p.gitPatch(d) || isPatchLanguage(d.Markdown().Language()))
}

func (p *Plugin) activePatch() plugin.Document {
	if d := p.h.ActiveDocument(); p.isPatch(d) {
		return d
	}
	return nil
}

func (p *Plugin) patchRepo(d plugin.Document) *repoState {
	if t, ok := p.diffTabs[d.ID()]; ok && t.tab.req.repo != nil {
		return t.tab.req.repo
	}
	if key := p.h.VirtualKey(d); strings.HasPrefix(key, commitKind) {
		root, _, _ := strings.Cut(strings.TrimPrefix(key, commitKind), "\x00")
		if r := p.repos[root]; r != nil && r.repo != nil {
			return r
		}
	}
	if ds, ok := p.docs[d.ID()]; ok && ds.repo != nil && ds.repo.repo != nil {
		return ds.repo
	}
	if d.Path() != "" {
		if r := p.discover(filepath.Dir(d.Path())); r != nil && r.repo != nil {
			return r
		}
	}
	return p.current()
}

func (p *Plugin) patchOf(d plugin.Document) *patchDoc {
	b := d.Buffer()
	if pd, ok := p.patches[d.ID()]; ok && pd.version == b.Version() {
		return pd
	}
	lines := snapshot(b)
	pd := &patchDoc{version: b.Version(), lines: lines, files: gitstate.ParsePatch(lines)}
	if len(lines) <= maxPatchHighlit {
		pd.code, pd.sign = highlightPatch(lines, pd.files)
	}
	p.patches[d.ID()] = pd
	return pd
}

type side struct {
	text []string
	at   []int
}

func (s *side) add(line int, text string) {
	s.text = append(s.text, text)
	s.at = append(s.at, line)
}

func highlightPatch(lines []string, files []gitstate.PatchFile) (map[int][]markdown.Span, map[int]byte) {
	code, sign := map[int][]markdown.Span{}, map[int]byte{}
	for _, f := range files {
		lang := markdown.DetectLanguage(f.Path(), "")
		var old, cur side
		for _, h := range f.Hunks {
			oldLeft, newLeft := h.OldCount, h.NewCount
			for i := h.Line + 1; i < len(lines) && (oldLeft > 0 || newLeft > 0); i++ {
				l := lines[i]
				switch {
				case strings.HasPrefix(l, "+"):
					cur.add(i, l[1:])
					sign[i] = '+'
					newLeft--
				case strings.HasPrefix(l, "-"):
					old.add(i, l[1:])
					sign[i] = '-'
					oldLeft--
				case strings.HasPrefix(l, `\`):
				default:
					cur.add(i, strings.TrimPrefix(l, " "))
					oldLeft--
					newLeft--
				}
			}
		}
		if lang == markdown.LanguageMarkdown || lang == markdown.LanguageText || isPatchLanguage(lang) {
			continue
		}
		for _, s := range []side{old, cur} {
			if len(s.text) == 0 {
				continue
			}
			c := markdown.NewCache(markdown.Lines(s.text))
			c.SetLanguage(lang)
			c.Prepare(len(s.text) - 1)
			for i, at := range s.at {
				code[at] = c.Line(i)
			}
		}
	}
	return code, sign
}

func (p *Plugin) decoratePatch(d plugin.Document, line int, out *plugin.LineDecorations) {
	pd := p.patchOf(d)
	sign, changed := pd.sign[line]
	spans := pd.code[line]
	if !changed && spans == nil {
		return
	}
	if _, mono := p.h.ColorDepth(); mono {
		return
	}
	text := d.Buffer().Line(line)
	if len(text) <= 1 {
		return
	}
	base := p.h.Style(theme.EditorBG).BG
	layer := draw.Style{FG: p.h.Style(theme.Text).FG}
	if changed && base.Set {
		role := theme.CodeInserted
		if sign == '-' {
			role = theme.CodeDeleted
		}
		layer.BG = base.Mix(p.h.Style(role).FG, 0.18)
	}
	if spans != nil || changed {
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: 1, End: len(text), Style: &layer, Priority: plugin.LayerMarkup - 2})
	}
	for _, s := range spans {
		role, ok := markdown.CodeRole(s.Kind)
		if !ok || s.End+1 > len(text) {
			continue
		}
		st := draw.Style{FG: p.h.Style(role).FG}
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: s.Start + 1, End: s.End + 1, Style: &st, Priority: plugin.LayerMarkup - 1})
	}
}

func (p *Plugin) patchOutline() {
	d := p.activePatch()
	if d == nil {
		return
	}
	pd := p.patchOf(d)
	if len(pd.files) == 0 {
		p.h.SetStatusMessage("No files in this patch")
		return
	}
	var items []plugin.PickItem
	cursor := d.Buffer().Cursor().Line
	for _, f := range pd.files {
		items = append(items, plugin.PickItem{Label: patchFileLabel(f), Detail: patchStatusWord(f.Status), Data: f.Line, Current: f.Line <= cursor})
		for _, h := range f.Hunks {
			label := "@@ -" + itoa(h.OldStart) + " +" + itoa(h.NewStart) + " @@"
			if h.Context != "" {
				label += " " + h.Context
			}
			items = append(items, plugin.PickItem{Label: "  " + label, FilterText: label + " " + f.Path(), Data: h.Line, Current: h.Line <= cursor})
		}
	}
	current := -1
	for i, it := range items {
		if it.Current {
			current = i
		}
		items[i].Current = false
	}
	if current >= 0 {
		items[current].Current = true
	}
	origin := d.Buffer().Selection()
	accepted := false
	reveal := func(item plugin.PickItem) {
		at := buffer.Pos{Line: item.Data.(int)}
		d.Buffer().SetSelection(buffer.Selection{Anchor: at, Head: at})
		p.h.RevealPosition(d, at)
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Go to File or Hunk in " + d.Name(), Placeholder: plural(len(pd.files), "file") + " · type to filter", Items: items,
		OnHighlight: reveal,
		OnAccept: func(item plugin.PickItem) {
			accepted = true
			reveal(item)
			p.h.FocusEditor()
		},
		OnCancel: func() {
			if !accepted {
				d.Buffer().SetSelection(origin)
				p.h.RevealPosition(d, origin.Head)
			}
		},
	})
}

func patchFileLabel(f gitstate.PatchFile) string {
	if f.Status == 'R' && f.Old != "" && f.New != "" {
		return f.Old + " → " + f.New
	}
	return f.Path()
}

func patchStatusWord(s byte) string {
	switch s {
	case 'A':
		return "added"
	case 'D':
		return "deleted"
	case 'R':
		return "renamed"
	}
	return "modified"
}

func (p *Plugin) patchTarget(d plugin.Document, at buffer.Pos) (*repoState, string, buffer.Pos, bool) {
	pd := p.patchOf(d)
	f, line, ok := gitstate.PatchTarget(pd.files, pd.lines, at.Line)
	if !ok {
		p.h.SetStatusMessage("No file at this line of the patch")
		return nil, "", buffer.Pos{}, false
	}
	if t, ok := p.diffTabs[d.ID()]; ok && !t.tab.req.hasNew {
		f.New, f.Old = "", nonEmpty(t.tab.req.oldPath, f.Old)
	}
	if f.New == "" {
		p.h.Toast(plugin.ToastInfo, f.Old+" is deleted in this patch.")
		return nil, "", buffer.Pos{}, false
	}
	r := p.patchRepo(d)
	if r == nil || r.repo == nil {
		p.h.SetStatusMessage("This patch is not inside a git repository")
		return nil, "", buffer.Pos{}, false
	}
	col := 0
	if text := d.Buffer().Line(at.Line); at.Col > 0 && len(text) > 0 && strings.ContainsRune("+- ", rune(text[0])) {
		col = at.Col - 1
	}
	return r, f.New, buffer.Pos{Line: line, Col: col}, true
}

func (p *Plugin) openPatchLine(definition bool) {
	d := p.activePatch()
	if d == nil {
		return
	}
	r, rel, at, ok := p.patchTarget(d, d.Buffer().Cursor())
	if !ok {
		return
	}
	opened, err := p.h.OpenDocumentAt(r.repo.Abs(rel), at)
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+rel+": "+plugin.ErrorReason(err))
		return
	}
	p.h.FocusEditor()
	pos := opened.Buffer().Clamp(at)
	opened.Buffer().SetSelection(buffer.Selection{Anchor: pos, Head: pos})
	p.h.RevealPosition(opened, pos)
	if !definition || isPatchLanguage(opened.Markdown().Language()) {
		return
	}
	switch opened.Markdown().Language() {
	case markdown.LanguageMarkdown, markdown.LanguageText:
		return
	}
	if _, _, onName := cc.IdentifierAt(opened.Buffer().Line(pos.Line), pos.Col); onName {
		p.h.RunCommand("code.go-to-definition")
	}
}

func (p *Plugin) patchKey(d plugin.Document, e plugin.KeyEvent) bool {
	if (e.Key != "enter" && e.Key != "g") || !p.gitPatch(d) || !d.Buffer().Selection().Empty() {
		return false
	}
	if d != p.h.ActiveDocument() {
		return false
	}
	p.openPatchLine(false)
	return true
}

func (p *Plugin) registerPatchDocs() {
	p.h.AddCommand(plugin.Command{
		ID: "git.patch-outline", Title: "Go to File or Hunk in Patch…", Category: category, Keys: []string{"ctrl+shift+o", "alt+m"},
		Keywords: []string{"diff", "outline", "symbol", "hunk"}, Scope: plugin.ScopeEditor,
		Enabled: func() bool { return p.activePatch() != nil }, Run: p.patchOutline,
	})
	p.h.AddCommand(plugin.Command{
		ID: "git.patch-open-line", Title: "Open File at This Diff Line", Category: category, Keys: []string{"f12"},
		Keywords: []string{"diff", "go to definition", "jump", "source"}, Scope: plugin.ScopeEditor,
		Enabled: func() bool { return p.activePatch() != nil }, Run: func() { p.openPatchLine(true) },
	})
	p.h.AddKeyInterceptor(patchKeyOrder, p.patchKey)
	p.h.AddContextMenu(plugin.ContextEditor, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if !p.isPatch(ctx.Doc) {
			return nil
		}
		return []plugin.MenuItem{plugin.CommandItem("git.patch-open-line"), plugin.CommandItem("git.patch-outline"), plugin.Separator()}
	})
}

func (p *Plugin) showBlameCommit() {
	r, ds, ok := p.activeEntry()
	if !ok {
		return
	}
	line := ds.doc.Buffer().Cursor().Line
	p.blameCommitAt(r, ds, line)
}

func (p *Plugin) blameCommitAt(r *repoState, ds *docState, line int) {
	b := ds.doc.Buffer()
	show := func(lines []gitstate.BlameLine) {
		if line >= len(lines) || lines[line].Commit == nil {
			p.h.SetStatusMessage("No commit for this line")
			return
		}
		c := lines[line].Commit
		if c.Uncommitted() {
			p.h.Toast(plugin.ToastInfo, "This line is not committed yet.")
			return
		}
		p.showCommitFiles(r, *c, ds.rel, lines[line].Line-1)
	}
	if ds.blameV == b.Version() && ds.blame != nil {
		show(ds.blame)
		return
	}
	repo, rel, content := r.repo, ds.rel, b.Bytes()
	plugin.Async(p.h, func() ([]gitstate.BlameLine, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Blame(ctx, rel, content)
	}, func(lines []gitstate.BlameLine, err error) {
		if err != nil {
			p.fail(r, "blame", err)
			return
		}
		show(lines)
	})
}

func (p *Plugin) revealPatchFile(d plugin.Document, rel string) {
	for _, f := range p.patchOf(d).files {
		if f.New == rel || f.Old == rel {
			at := buffer.Pos{Line: f.Line}
			d.Buffer().SetSelection(buffer.Selection{Anchor: at, Head: at})
			p.h.RevealPosition(d, at)
			return
		}
	}
}

func (p *Plugin) showCommitFiles(r *repoState, c gitstate.Commit, rel string, line int) {
	repo := r.repo
	done := p.h.Busy("Loading commit…")
	plugin.Async(p.h, func() ([]gitstate.ChangedFile, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		files, err := repo.DiffNames(ctx, c.Hash+"^", c.Hash)
		if err == nil {
			return files, nil
		}
		names, err := repo.CommitFiles(ctx, c.Hash)
		for _, n := range names {
			files = append(files, gitstate.ChangedFile{Status: 'A', Path: n})
		}
		return files, err
	}, func(files []gitstate.ChangedFile, err error) {
		done()
		if err != nil {
			p.fail(r, "show", err)
			return
		}
		list, at := &fileList{repo: r}, 0
		for i, f := range files {
			old := nonEmpty(f.Orig, f.Path)
			req := diffRequest{
				title: f.Path, detail: renamedFrom(f.Orig), before: "Before " + c.Short, after: c.Short + " " + c.Subject + " · " + c.Author,
				oldRev: c.Hash + "^", oldPath: old, newRev: c.Hash, newPath: f.Path,
				line: -1, hasOld: f.Status != 'A', hasNew: f.Status != 'D',
			}
			if f.Path == rel {
				at, req.line = i, max(line, 0)
			}
			list.reqs = append(list.reqs, req)
		}
		if len(list.reqs) == 0 {
			p.openCommitAt(r, c, rel)
			return
		}
		p.openFromList(list, at)
	})
}
