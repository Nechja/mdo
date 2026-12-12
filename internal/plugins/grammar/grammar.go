package grammar

import (
	"fmt"
	"slices"
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/proofing"
	"mdoffice/internal/ports"
)

const (
	ID = "grammar"

	saveCommand = "file.save"

	CheckCommand       = "grammar.check"
	CancelCommand      = "grammar.cancel"
	SetupCommand       = "grammar.setup"
	DismissAllCommand  = "grammar.dismiss-all"
	FixAllCommand      = "grammar.fix-all"
	ToggleCommand      = "grammar.toggle"
	CheckOnSaveCommand = "grammar.check-on-save"

	recheckDelay = 400 * time.Millisecond
)

type Plugin struct {
	h            plugin.Host
	hub          *proofing.Hub
	port         ports.GrammarBackend
	rules        ports.GrammarChecker
	provider     string
	backend      string
	docs         map[int]*docIssues
	revision     uint64
	modelRun     *job
	checker      ports.ModelGrammarChecker
	checkerKey   string
	lastError    string
	missingModel string
	own          *ownEdit
	recheckSoon  func()
	savingByKey  int
}

func New(backend ports.GrammarBackend) *Plugin {
	var r ports.GrammarChecker
	if backend != nil {
		r = backend.Rules()
	}
	return &Plugin{docs: map[int]*docIssues{}, port: backend, rules: r}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Grammar", Description: "Grammar checking with built-in rules or a local AI model"}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func backendOf(g settings.Grammar) string {
	return effectiveProvider(g) + "\x00" + g.BaseURL + "\x00" + g.Model + "\x00" + g.APIKey
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	cfg := h.Settings().Grammar
	p.provider, p.backend = effectiveProvider(cfg), backendOf(cfg)
	p.recheckSoon = h.Debounce(recheckDelay, p.recheckDirty)
	h.AddDecorator(p.decorate)
	h.AddHoverProvider(p.hover)
	h.AddContextMenu(plugin.ContextEditor, p.contextMenu)
	h.AddDocumentListener(p.onDocument)
	h.AddSettingsListener(p.settingsChanged)
	h.AddKeyInterceptor(100, p.cancelOnEscape)
	h.AddKeyInterceptor(101, p.noteSaveKey)
	p.registerCommands()
	p.offerLocalAI()
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "grammar.state", Side: plugin.SideRight, Priority: plugin.StatusPriorityGrammar,
		Text:    p.activeStatusText,
		OnClick: p.statusClicked,
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "grammar.off", Side: plugin.SideRight, Priority: plugin.StatusPriorityInactiveFeature,
		Text:    p.inactiveStatusText,
		OnClick: p.openSetup,
	})
	p.hub = proofing.Attach(h, ID, source{p})
}

func (p *Plugin) cancelOnEscape(_ plugin.Document, e plugin.KeyEvent) bool {
	return e.Key == "esc" && p.cancelModelRun("Grammar check cancelled")
}

func (p *Plugin) noteSaveKey(d plugin.Document, e plugin.KeyEvent) bool {
	p.savingByKey = 0
	if slices.Contains(p.h.AllCommandKeys(saveCommand), e.Key) {
		p.savingByKey = d.ID()
	}
	return false
}

func (p *Plugin) explicitSave(d plugin.Document) bool {
	byKey := p.savingByKey == d.ID()
	p.savingByKey = 0
	return byKey || p.h.Settings().Autosave.Mode == settings.AutosaveOff
}

func (p *Plugin) onDocument(e plugin.DocumentEvent) {
	switch e.Kind {
	case plugin.DocumentChanged:
		p.documentChanged(e.Doc, e.Change)
	case plugin.DocumentOpened, plugin.DocumentActivated:
		if p.provider == settings.GrammarRules && !p.state(e.Doc).checked {
			p.checkWholeWithRules(e.Doc, false)
		}
	case plugin.DocumentSaved:
		if p.explicitSave(e.Doc) && p.provider == settings.GrammarOpenAI && p.h.Settings().Grammar.CheckOnSave {
			p.checkWithModel(e.Doc, false)
		}
	case plugin.DocumentClosed:
		if st := p.docs[e.Doc.ID()]; st != nil {
			for _, j := range append([]*job(nil), st.jobs...) {
				p.stop(j)
			}
		}
		delete(p.docs, e.Doc.ID())
		p.revision++
	}
}

func (p *Plugin) settingsChanged(s settings.Settings) {
	backend := backendOf(s.Grammar)
	if backend == p.backend {
		return
	}
	p.backend, p.provider = backend, effectiveProvider(s.Grammar)
	p.reset()
}

func (p *Plugin) reset() {
	for _, st := range p.docs {
		for _, j := range append([]*job(nil), st.jobs...) {
			p.stop(j)
		}
	}
	p.docs = map[int]*docIssues{}
	p.lastError, p.missingModel = "", ""
	p.revision++
	if d := p.h.ActiveDocument(); d != nil && p.provider == settings.GrammarRules {
		p.checkWholeWithRules(d, false)
	}
	p.h.Redraw()
}

func (p *Plugin) statusClicked() {
	if p.missingModel != "" {
		p.offerOtherModels(p.missingModel)
		return
	}
	p.openSetup()
}

func (p *Plugin) activeStatusText() string {
	if p.provider == settings.GrammarOff {
		return ""
	}
	return p.statusText()
}

func (p *Plugin) inactiveStatusText() string {
	if p.provider != settings.GrammarOff {
		return ""
	}
	return p.statusText()
}

func (p *Plugin) statusText() string {
	p.hub.Adopt(p.h, ID)
	if d := p.h.ActiveDocument(); d == nil || p.h.ActiveViewID(d) != "" {
		return ""
	}
	switch {
	case p.provider == settings.GrammarOff:
		return "Grammar: off"
	case p.provider == settings.GrammarRules:
		return "Grammar: basic"
	case p.modelRun != nil:
		return "Grammar: checking…"
	case p.missingModel != "":
		return missingModelStatus
	case p.lastError != "":
		return "Grammar: error"
	}
	if model := p.h.Settings().Grammar.Model; model != "" {
		return "Grammar: " + model
	}
	return "Grammar: no model"
}

func (p *Plugin) check() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	switch p.provider {
	case settings.GrammarRules:
		p.checkWholeWithRules(d, true)
	case settings.GrammarOpenAI:
		p.checkWithModel(d, true)
	default:
		p.h.SetStatusMessage("Grammar checking is off — choose how to check")
		p.openSetup()
	}
}

func (p *Plugin) update(change func(g *settings.Grammar)) {
	if err := p.h.UpdateSettings(func(s *settings.Settings) { change(&s.Grammar) }); err != nil {
		p.h.Toast(plugin.ToastError, "Grammar: "+err.Error())
	}
}

func (p *Plugin) registerCommands() {
	h := p.h
	hasDocument := func() bool { return h.ActiveDocument() != nil }
	h.AddCommand(plugin.Command{
		ID: CheckCommand, Title: "Check Grammar", Category: "Tools", Keys: []string{"f6"},
		Enabled: hasDocument, Run: p.check,
	})
	h.AddCommand(plugin.Command{
		ID: CancelCommand, Title: "Cancel Grammar Check", Category: "Tools",
		Enabled: func() bool { return p.modelRun != nil },
		Run:     func() { p.cancelModelRun("Grammar check cancelled") },
	})
	h.AddCommand(plugin.Command{
		ID: SetupCommand, Title: "AI Setup…", Category: "Tools", Run: p.openSetup,
		Keywords: []string{"ai", "llm", "ollama", "lm studio", "llama.cpp", "local model", "model server", "grammar", "writing help", "set up ai"},
	})
	h.AddCommand(plugin.Command{
		ID: AgentCommand, Title: "Connect an AI Agent…", Category: "Tools", Run: p.openAgent,
		Keywords: []string{"mcp", "agent", "ai agent", "claude", "claude code", "claude desktop", "antigravity", "agy", "connect"},
	})
	h.AddCommand(plugin.Command{
		ID: DismissAllCommand, Title: "Dismiss All Grammar Issues", Category: "Tools",
		Enabled: func() bool {
			d := h.ActiveDocument()
			return d != nil && p.docs[d.ID()] != nil && len(p.docs[d.ID()].issues) > 0
		},
		Run: p.dismissAll,
	})
	h.AddCommand(plugin.Command{
		ID: FixAllCommand, Title: "Fix All Grammar Issues", Category: "Tools",
		Enabled: func() bool {
			d := h.ActiveDocument()
			if d == nil {
				return false
			}
			edits, _ := p.fixable(d)
			return len(edits) > 0
		},
		Run: p.fixAll,
	})
	h.AddCommand(plugin.Command{
		ID: ToggleCommand, Title: "Grammar Checking", Category: "Tools",
		Checked: func() bool { return p.provider != settings.GrammarOff },
		Run: func() {
			on := p.provider == settings.GrammarOff
			p.update(func(g *settings.Grammar) {
				g.Enabled = on
				if on && g.Provider == settings.GrammarOff {
					g.Provider = settings.GrammarRules
				}
			})
		},
	})
	h.AddCommand(plugin.Command{
		ID: CheckOnSaveCommand, Title: "Check Grammar on Save", Category: "Tools",
		Checked: func() bool { return h.Settings().Grammar.CheckOnSave },
		Run: func() {
			on := !h.Settings().Grammar.CheckOnSave
			p.update(func(g *settings.Grammar) { g.CheckOnSave = on })
		},
	})
	h.AddMenuItems(plugin.MenuTools, 15, plugin.Submenu("Grammar",
		plugin.CommandItem(CheckCommand), plugin.CommandItem(CancelCommand), plugin.CommandItem(FixAllCommand), plugin.CommandItem(DismissAllCommand),
		plugin.CommandItem(ToggleCommand), plugin.CommandItem(CheckOnSaveCommand), plugin.CommandItem(SetupCommand), plugin.CommandItem(AgentCommand)))
}
