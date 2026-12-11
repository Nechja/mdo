package core

import (
	"io/fs"
	"path"

	"mdoffice/internal/plugin"
)

const ID = "core"

type Plugin struct {
	h         plugin.Host
	tree      *fileTree
	recent    []string
	templates *templateMemory
	session   sessionTheme
	plain     plainFolder
	codeViews map[int]string

	candidateDeclined bool
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Core", Description: "File, edit and view commands, the file tree and the status bar", Remembers: []string{recentCommandsOption, codeViewOption}}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.loadRecentCommands()
	p.registerFileCommands()
	p.registerFolderCommands()
	p.registerGallery()
	p.registerMoveCommands()
	p.registerEditCommands()
	p.registerViewCommands()
	p.registerGoCommands()
	p.registerHelpCommands()
	p.registerMenus()
	p.registerStatus()
	p.registerLanguage()
	p.registerCodeView()
	p.registerFileTree()
	p.registerFolds()
	p.registerCompare()
	p.registerVersions()
	p.h.AddDocumentListener(p.followTemplateNotes)
}

func (p *Plugin) command(id, title, category string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Run: run})
}

func (p *Plugin) hasDocument() bool { return p.h.ActiveDocument() != nil }

func (p *Plugin) documentCommand(id, title, category string, run func(d plugin.Document), keys ...string) {
	p.h.AddCommand(plugin.Command{
		ID: id, Title: title, Category: category, Keys: keys, Enabled: p.hasDocument,
		Run: func() {
			if d := p.h.ActiveDocument(); d != nil {
				run(d)
			}
		},
	})
}

func (p *Plugin) fail(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+describeError(err))
	}
}

func describeError(err error) string {
	if pathErr, ok := err.(*fs.PathError); ok {
		return path.Base(pathErr.Path) + ": " + pathErr.Err.Error()
	}
	return err.Error()
}
