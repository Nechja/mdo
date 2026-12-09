package testplugin

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const ID = "testplugin"

type Plugin struct {
	h          plugin.Host
	events     *eventLog
	outline    *outlinePanel
	inspector  *inspectorPanel
	grammar    grammarState
	mentions   mentionState
	counters   counters
	themeTrail []string
	quit       quitMode
}

type counters struct {
	globalRuns    int
	editorRuns    int
	statusClicks  int
	idleRuns      int
	debounceRuns  int
	cursorMoves   int
	checkedToggle bool
	loud          bool
	radioChoice   string
}

func New() *Plugin { return &Plugin{events: &eventLog{}} }

func All() []plugin.Plugin {
	return []plugin.Plugin{New(), NewPanicPlugin(), NewOptionalPlugin()}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Test Plugin", Description: "Uses every extension point of the plugin API"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.counters.radioChoice = "small"
	p.registerCommandRunner()
	p.registerCommands()
	p.registerMenus()
	p.registerContextMenus()
	p.registerDecorations()
	p.registerKeyInterceptors()
	p.registerCompletion()
	p.registerHover()
	p.registerClicks()
	p.registerListeners()
	p.registerLifecycle()
	p.registerBlocks()
	p.registerGraphics()
	p.registerDocumentOptions()
	p.registerVirtual()
	p.registerPanels()
	p.registerOverlays()
	p.registerDialogs()
	p.registerGridView()
	p.registerStatus()
	p.registerDocumentServices()
	p.registerEnvironmentServices()
	p.registerAsync()
	p.runActivationDemo()
}

func (p *Plugin) command(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: ID + "." + id, Title: title, Category: "Test", Keys: keys, Run: run})
}

func (p *Plugin) documentCommand(id, title string, run func(d plugin.Document), keys ...string) {
	p.h.AddCommand(plugin.Command{
		ID: ID + "." + id, Title: title, Category: "Test", Keys: keys,
		Enabled: func() bool { return p.h.ActiveDocument() != nil },
		Run: func() {
			if d := p.h.ActiveDocument(); d != nil {
				run(d)
			}
		},
	})
}

func (p *Plugin) report(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+err.Error())
	}
}

type documentLines struct{ b *buffer.Buffer }

func (s documentLines) Len() int          { return s.b.LineCount() }
func (s documentLines) Line(i int) string { return s.b.Line(i) }

func linesOf(d plugin.Document) documentLines { return documentLines{d.Buffer()} }
