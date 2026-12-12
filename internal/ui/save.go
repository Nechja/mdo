package ui

import (
	"errors"
	"io/fs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/filename"
	"mdoffice/internal/plugin"
	"path"
	"path/filepath"
	"strings"
)

var (
	errNotOpen         = errors.New("document is not open")
	errUnknownView     = errors.New("unknown document view")
	errViewUnavailable = errors.New("this view is not available here")
	errEditHeld        = errors.New("an edit is still open in the view: the new text is offered once it is done")
)

func (m *Model) workspaceEvent(e app.Event) {
	m.dirty = true
	switch e.Kind {
	case app.DocOpened:
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentOpened, Doc: e.Doc})
	case app.DocChanged:
		m.lastEdit = m.now()
		m.scheduleAutosave()
		m.scheduleHotExit()
		if t := m.tabOf(e.Doc); t != nil && t.view != nil {
			view := t.view
			m.registry.Guard(t.viewOwner, func() { view.DocumentChanged(e.Change) })
		}
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentChanged, Doc: e.Doc, Change: e.Change})
	case app.DocSaved:
		delete(m.autosave.errors, e.Doc.ID())
		delete(m.autosave.unwritable, path.Dir(e.Doc.Path()))
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentSaved, Doc: e.Doc, Autosaved: e.Autosaved})
	case app.DocClosed:
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentClosed, Doc: e.Doc})
	case app.DocRenamed:
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentRenamed, Doc: e.Doc})
	}
}

func (m *Model) dropClosedTabs() {
	for i := len(m.tabs) - 1; i >= 0; i-- {
		t := m.tabs[i]
		if !t.welcome && m.workspace.Document(t.doc.ID()) == nil {
			if closer, ok := t.view.(plugin.Closer); ok {
				m.registry.Guard(t.viewOwner, closer.Close)
			}
			t.ed.Close()
			m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
			if m.active > i {
				m.active--
			}
		}
	}
	if len(m.tabs) == 0 {
		m.active = -1
		m.showWelcome()
		return
	}
	if m.active >= len(m.tabs) {
		m.active = len(m.tabs) - 1
	}
	m.activateCurrent()
}

func (m *Model) saveTab(t *tab, then func()) error {
	if t.welcome {
		return nil
	}
	if t.doc.Virtual() != "" {
		m.setStatus(t.doc.Name() + " is a read-only view and has nothing to save")
		return buffer.ErrReadOnly
	}
	if t.doc.Untitled() {
		m.promptSaveAs(t, then)
		return app.ErrUntitled
	}
	if m.unresolved(t.doc) > 0 {
		m.confirmConflictSave(t, then)
		return errUnresolvedConflict
	}
	if err := m.workspace.Save(t.doc); err != nil {
		if errors.Is(err, app.ErrChangedOnDisk) {
			m.promptExternalChange(t.doc)
			return err
		}
		if errors.Is(err, app.ErrNotKept) {
			m.confirmUnkeptOverwrite(t.doc, t.doc.Name(), func() { _ = m.saveTab(t, then) })
			return err
		}
		if m.folderUnwritable(t.doc, err) {
			m.toastUnwritable(t.doc)
			return err
		}
		m.toast(plugin.ToastError, "Could not save "+t.doc.Name()+": "+m.pathProblem(err, t.doc.Name())+m.saveElsewhereHint())
		return err
	}
	m.setStatus("Saved " + t.doc.Name())
	m.rememberRecent(t.doc.Path())
	if then != nil {
		then()
	}
	return nil
}

var errUnresolvedConflict = errors.New("the note has an unresolved conflict")

func (m *Model) confirmUnkeptOverwrite(d *app.Document, name string, retry func()) {
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Earlier version not kept",
		Message: "MDO could not keep the copy of " + name + " that is on disk in its history first. Saving now replaces that text for good. Save anyway?",
		Buttons: []plugin.Button{{Label: "Cancel", Default: true}, {Label: "Save Anyway", Danger: true}},
		OnChoice: func(i int) {
			if i == 1 {
				m.workspace.OverwriteUnkept(d)
				retry()
			}
		},
	})
}

func (m *Model) saveTabAs(t *tab, path string) error {
	if t.doc.Virtual() != "" {
		return m.saveVirtualCopy(t, path)
	}
	if err := m.workspace.SaveAs(t.doc, path); err != nil {
		if errors.Is(err, app.ErrNotKept) {
			m.confirmUnkeptOverwrite(t.doc, m.workspace.Rel(path), func() { _ = m.saveTabAs(t, path) })
			return err
		}
		m.toast(plugin.ToastError, "Could not save "+m.workspace.Rel(path)+": "+m.pathProblem(err, m.workspace.Rel(path)))
		return err
	}
	m.setStatus("Saved " + t.doc.Name())
	m.rememberRecent(t.doc.Path())
	m.noteOutsideVault(t.doc.Path(), "Saved")
	return nil
}

func (m *Model) saveVirtualCopy(t *tab, path string) error {
	if err := m.workspace.SaveCopy(t.doc, path); err != nil {
		if errors.Is(err, app.ErrNotKept) {
			m.confirmUnkeptOverwrite(t.doc, m.workspace.Rel(path), func() { _ = m.saveVirtualCopy(t, path) })
			return err
		}
		m.toast(plugin.ToastError, "Could not save "+m.workspace.Rel(path)+": "+m.pathProblem(err, m.workspace.Rel(path)))
		return err
	}
	if _, err := m.openPath(path); err != nil {
		m.toast(plugin.ToastError, "Saved "+m.workspace.Rel(path)+" but could not open it: "+m.pathProblem(err, m.workspace.Rel(path)))
		return err
	}
	m.setStatus("Saved a copy of " + t.doc.Name() + " as " + m.workspace.Rel(path))
	m.noteOutsideVault(path, "Saved")
	return nil
}

func (m *Model) noteOutsideVault(path, verb string) {
	if path == "" || m.workspace.Rel(path) != path {
		return
	}
	m.toast(plugin.ToastInfo, verb+" outside the notes folder: "+path)
}

var friendlyFileErrors = []struct {
	err  error
	text string
}{
	{app.ErrIsDirectory, "it is a folder"},
	{app.ErrBinaryFile, "it is not a text file"},
	{app.ErrFileTooBig, "it is larger than 64 MiB"},
	{app.ErrNotRegular, "it is a device or pipe, not a file"},
}

func (m *Model) pathProblem(err error, shown string) string {
	for _, f := range friendlyFileErrors {
		if errors.Is(err, f.err) {
			return f.text
		}
	}
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		return err.Error()
	}
	reason := pathErr.Err.Error()
	if where := m.workspace.Rel(filepath.ToSlash(pathErr.Path)); where != "" && where != shown {
		reason += " (" + where + ")"
	}
	return reason
}

func (m *Model) saveElsewhereHint() string {
	if keys := m.shownKeys("file.save-as"); keys != "" {
		return ". Save As (" + keys + ") can write it somewhere else."
	}
	return ". Save As can write it somewhere else."
}

func (m *Model) promptSaveAs(t *tab, then func()) {
	title := suggestedFileName(t.doc.Buffer(), t.doc.Name())
	if t.doc.Virtual() != "" {
		title = suggestedFileName(t.doc.Buffer(), "copy")
	}
	ext := saveExtension(t.doc.Markdown().Language())
	initial := title + ext
	switch {
	case t.doc.Virtual() == "" && !t.doc.Untitled():
		initial = m.workspace.Rel(t.doc.Path())
	case sourceCode(t.doc.Markdown().Language()):
		initial = path.Join(m.lastSaveFolder, t.doc.Name()+ext)
	default:
		if last, ok := m.lastFolderSaveName(title); ok {
			initial = last + ext
		} else if docs, ok := m.docsSaveName(t, title); ok {
			initial = docs + ext
		}
	}
	m.prompt(shellOwner, plugin.PromptOptions{
		Title:    "Save As",
		Label:    "File name, relative to the " + m.rootNoun() + ". Tab completes folders.",
		Initial:  initial,
		Validate: validateFileName,
		Complete: m.completePath,
		OnAccept: func(value string) {
			m.saveAsChecked(t, m.absPath(withExtension(strings.TrimSpace(value), ext)), then)
		},
	})
}

func (m *Model) rootNoun() string {
	if m.workspace.Root() != "" && m.folderFacts().code {
		return "project"
	}
	return "notes folder"
}

func validateFileName(value string) string {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return "Enter a file name"
	case strings.HasSuffix(value, "/"):
		return "That is a folder"
	}
	return filename.Unportable(value, "file")
}

func (m *Model) completePath(value string) []string {
	dir, prefix := filepath.Split(value)
	entries, err := m.workspace.List(m.absPath(dir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(strings.ToLower(e.Name), strings.ToLower(prefix)) {
			continue
		}
		candidate := dir + e.Name
		if e.IsDir {
			candidate += "/"
		}
		out = append(out, candidate)
	}
	return out
}

func (m *Model) saveAsChecked(t *tab, path string, then func()) {
	write := func() {
		if m.saveTabAs(t, path) != nil {
			return
		}
		m.rememberSaveFolder(path)
		if then != nil {
			then()
		}
	}
	info, err := m.opts.FS.Stat(path)
	if err != nil || path == t.doc.Path() {
		write()
		return
	}
	if info.IsDir() {
		m.toast(plugin.ToastError, m.workspace.Rel(path)+" is a folder")
		return
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Replace file?",
		Message: m.workspace.Rel(path) + " already exists. Replace it?",
		Buttons: []plugin.Button{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) {
			if index == 0 {
				write()
			}
		},
	})
}
