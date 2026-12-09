package ui

import (
	"strings"

	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/diffview"
)

func (h *host) OpenCompare(r plugin.CompareRequest) plugin.OverlayHandle {
	before := gitstate.SplitText([]byte(r.Before))
	afterText := r.After
	if r.Doc != nil {
		afterText = r.Doc.Buffer().Text()
	}
	after := gitstate.SplitText([]byte(afterText))
	lang := compareLanguage(r, before.Lines, after.Lines)
	prose := lang == "" || lang == markdown.LanguageMarkdown || lang == markdown.LanguageText
	var handle plugin.OverlayHandle
	reopening := false
	o := diffview.Options{
		Title: r.Title, Before: r.BeforeLabel, After: r.AfterLabel,
		Old: orEmpty(before.Lines), New: orEmpty(after.Lines), Binary: before.Binary || after.Binary,
		Language: lang, Line: -1, Start: r.StartChange, Prose: prose,
		SideBySide: prose && !h.m.diffInline,
	}
	if prose {
		o.OnLayout = func(side bool) { h.m.diffInline = !side }
	}
	switch {
	case r.OnOpenLine != nil:
		o.OnOpenLine = func(line int) {
			handle.Close()
			r.OnOpenLine(line)
		}
	case r.Doc != nil:
		o.OnOpenLine = func(line int) {
			handle.Close()
			h.ActivateDocument(r.Doc)
			h.RevealPosition(r.Doc, buffer.Pos{Line: line})
		}
	}
	for _, a := range r.Actions {
		run := a.Run
		o.Actions = append(o.Actions, diffview.Action{Key: a.Key, Label: a.Label, Run: func(c diffview.Change) { run(compareChange(c)) }})
	}
	if r.Doc != nil && !o.Binary {
		if r.Restore {
			o.Actions = append(o.Actions, diffview.Action{Key: "r", Label: "restore", Run: func(diffview.Change) {
				h.confirmRestore(r, before, func() { handle.Close() })
			}})
		}
		o.Actions = append(o.Actions, diffview.Action{Key: "b", Label: "take back", Run: func(c diffview.Change) {
			if c.Index < 0 || !h.takeBack(r.Doc, before.Lines[c.OldStart:c.OldEnd], c) {
				return
			}
			reopening = true
			handle.Close()
			next := r
			next.StartChange = c.Index
			h.OpenCompare(next)
		}})
	}
	handle = h.OpenOverlay(plugin.Overlay{
		Component: diffview.New(o), Modal: true,
		Measure: func(maxW, maxH int) (int, int) { return maxW, maxH },
		OnClose: func() {
			if !reopening && r.OnClose != nil {
				r.OnClose()
			}
		},
	})
	return handle
}

func compareLanguage(r plugin.CompareRequest, before, after []string) string {
	if r.Language != "" {
		return r.Language
	}
	name := r.Title
	if r.Doc != nil {
		name = r.Doc.Name()
	}
	first := ""
	for _, lines := range [][]string{after, before} {
		if len(lines) > 0 {
			first = lines[0]
			break
		}
	}
	return markdown.DetectLanguage(name, first)
}

func orEmpty(lines []string) []string {
	if lines == nil {
		return []string{}
	}
	return lines
}

func compareChange(c diffview.Change) plugin.CompareChange {
	return plugin.CompareChange{Index: c.Index, BeforeStart: c.OldStart, BeforeEnd: c.OldEnd, AfterStart: c.NewStart, AfterEnd: c.NewEnd}
}

func (h *host) takeBack(d plugin.Document, lines []string, c diffview.Change) bool {
	b := d.Buffer()
	var err error
	switch {
	case c.NewEnd > c.NewStart:
		err = d.ReplaceLines(c.NewStart, c.NewEnd-1, lines)
	case c.NewStart < b.LineCount():
		at := buffer.Pos{Line: c.NewStart}
		err = d.Apply([]buffer.Edit{{Range: buffer.Range{Start: at, End: at}, Text: strings.Join(lines, "\n") + "\n"}})
	default:
		end := b.End()
		err = d.Apply([]buffer.Edit{{Range: buffer.Range{Start: end, End: end}, Text: "\n" + strings.Join(lines, "\n")}})
	}
	if err != nil {
		h.Toast(plugin.ToastError, "Could not take the change back: "+plugin.ErrorReason(err))
		return false
	}
	h.m.setStatus("Took the change back" + h.m.undoHint())
	return true
}

func (m *Model) undoHint() string {
	if keys := m.shownKeys("editor.undo"); keys != "" {
		return " · " + keys + " undoes it"
	}
	return ""
}

func (h *host) confirmRestore(r plugin.CompareRequest, before gitstate.Text, closeCompare func()) {
	d := r.Doc
	from := r.BeforeLabel
	if from == "" {
		from = "the other side"
	}
	h.m.confirm(h.Owner, plugin.ConfirmOptions{
		Title:   "Restore This Version",
		Message: "Replace the text of " + d.Name() + " with the version from " + from + "? You can undo this.",
		Buttons: []plugin.Button{{Label: "Restore", Default: true}, {Label: "Cancel"}},
		OnChoice: func(index int) {
			if index != 0 {
				return
			}
			text := strings.Join(before.Lines, "\n")
			if before.FinalNewline {
				text += "\n"
			}
			if err := d.Apply([]buffer.Edit{{Range: buffer.Range{End: d.Buffer().End()}, Text: text}}); err != nil {
				h.Toast(plugin.ToastError, "Could not restore: "+plugin.ErrorReason(err))
				return
			}
			closeCompare()
			h.m.setStatus("Restored the version from " + from + h.m.undoHint())
		},
	})
}

const viewChangesLabel = "View Changes"

func (m *Model) compareWithDisk(d *app.Document, before, after string, onClose func()) {
	data, err := m.opts.FS.ReadFile(d.Path())
	if err != nil {
		m.toast(plugin.ToastError, "Could not read "+d.Name()+": "+m.pathProblem(err, d.Name()))
		onClose()
		return
	}
	m.hostFor(shellOwner).OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: before, AfterLabel: after, Before: string(data), Doc: d, OnClose: onClose})
}
