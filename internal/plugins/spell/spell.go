package spell

import (
	"fmt"
	"mdoffice/internal/core/markdown"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/proofing"
)

const (
	ID = "spell"

	ToggleCommand     = "spell.toggle"
	CheckCommand      = "spell.check"
	LanguageCommand   = "spell.language"
	DictionaryCommand = "spell.dictionary"

	recheckDelay    = 150 * time.Millisecond
	sweepDelay      = 700 * time.Millisecond
	suggestionCount = 5
)

type Plugin struct {
	h           plugin.Host
	hub         *proofing.Hub
	checker     *corespell.Checker
	setting     string
	enabled     bool
	loaded      bool
	loadError   string
	docs        map[int]*docState
	revision    uint64
	typing      typingState
	suggested   suggestionCache
	recheckSoon func()
	sweepSoon   func()
	missing     corespell.Language
	missingWhy  string
	lookingUp   bool
	folderOff   bool
	notes       map[int]noteSkip
}

func New() *Plugin { return &Plugin{docs: map[int]*docState{}, notes: map[int]noteSkip{}} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Spelling", Description: "Spellcheck as you type, quick fixes and a personal dictionary"}
}

func languageName(l corespell.Language) string { return corespell.LanguageName(l) }

func resolveLanguage(setting string, getenv func(string) string) corespell.Language {
	if setting == "" || setting == settings.LanguageAuto {
		return corespell.LocaleLanguage(getenv)
	}
	return corespell.Language(setting)
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	cfg := h.Settings().Spell
	p.enabled = cfg.Enabled
	p.setting = cfg.Language
	p.folderOff = folderOff(h.Settings())
	lang := resolveLanguage(cfg.Language, h.Getenv)
	checker, err := corespell.New(lang)
	if err != nil {
		checker, err = corespell.New(corespell.EnUS)
	}
	if err != nil {
		h.Logf("spell: %v", err)
		return
	}
	p.checker = checker
	p.declareOptions()
	p.recheckSoon = h.Debounce(recheckDelay, p.recheckPending)
	p.sweepSoon = h.Debounce(sweepDelay, p.sweepActive)
	p.loadDictionaries()
	if !corespell.HasDictionary(lang) {
		p.findDictionary(lang)
	}
	p.learnTitles()
	h.AddVaultListener(p.learnTitles)

	h.AddDecorator(p.decorate)
	h.AddDocumentListener(p.onDocument)
	h.AddCursorListener(p.cursorMoved)
	h.AddTextInputObserver(func(d plugin.Document, _ string) { p.noteTyping(d) })
	h.AddKeyInterceptor(0, p.observeDeletion)
	h.AddSettingsListener(p.settingsChanged)
	h.AddHoverProvider(p.hover)
	h.AddContextMenu(plugin.ContextEditor, p.contextMenu)
	p.registerCommands()
	p.registerStatus()
	p.hub = proofing.Attach(h, ID, source{p})
}

func (p *Plugin) loadDictionaries() {
	checker, store := p.checker, p.h.Config()
	p.loaded = false
	plugin.Async(p.h, func() ([]string, error) {
		words, err := store.LoadDictionary()
		if err != nil {
			return nil, err
		}
		return words, checker.Wait()
	}, func(words []string, err error) {
		if err != nil {
			p.loadError = err.Error()
			p.h.Logf("spell: %v", err)
		}
		if words != nil {
			checker.Load(words)
		}
		if waitErr := checker.Wait(); waitErr != nil {
			p.loadError = waitErr.Error()
			return
		}
		p.loaded = true
		p.invalidateAll()
	})
}

func (p *Plugin) observeDeletion(d plugin.Document, e plugin.KeyEvent) bool {
	switch e.Key {
	case "backspace", "shift+backspace", "delete", "ctrl+backspace", "ctrl+delete", "alt+backspace":
		p.noteTyping(d)
	}
	return false
}

func (p *Plugin) onDocument(e plugin.DocumentEvent) {
	switch e.Kind {
	case plugin.DocumentChanged:
		p.documentChanged(e.Doc, e.Change)
	case plugin.DocumentOpened, plugin.DocumentActivated:
		p.typing.active = false
		p.sweep(e.Doc)
	case plugin.DocumentClosed:
		delete(p.docs, e.Doc.ID())
		delete(p.notes, e.Doc.ID())
		p.revision++
	}
}

func (p *Plugin) settingsChanged(s settings.Settings) {
	if s.Spell.Enabled != p.enabled {
		p.enabled = s.Spell.Enabled
		p.invalidateAll()
	}
	if off := folderOff(s); off != p.folderOff {
		p.folderOff = off
		p.invalidateAll()
	}
	p.setting = s.Spell.Language
	if lang := resolveLanguage(s.Spell.Language, p.h.Getenv); lang != p.checker.Language() || p.missing != "" {
		p.useLanguage(lang)
	}
}

func (p *Plugin) applyLanguage(lang corespell.Language) {
	if err := p.checker.SetLanguage(lang); err != nil {
		p.h.Toast(plugin.ToastError, "Spelling: "+err.Error())
		return
	}
	checker := p.checker
	p.loaded = false
	p.revision++
	plugin.Async(p.h, func() (struct{}, error) { return struct{}{}, checker.Wait() }, func(_ struct{}, err error) {
		if err != nil {
			p.loadError = err.Error()
			p.h.Toast(plugin.ToastError, "Spelling: "+err.Error())
			return
		}
		if checker.Language() != lang {
			return
		}
		p.loaded = true
		p.invalidateAll()
	})
}

func (p *Plugin) setEnabled(on bool) {
	p.report(p.h.UpdateSettings(func(s *settings.Settings) { s.Spell.Enabled = on }))
}

func (p *Plugin) setLanguage(setting string) {
	p.report(p.h.UpdateSettings(func(s *settings.Settings) { s.Spell.Language = setting }))
	p.h.SetStatusMessage("Spelling language: " + settingLabel(setting, p.h.Getenv))
}

func settingLabel(setting string, getenv func(string) string) string {
	if setting == "" || setting == settings.LanguageAuto {
		return corespell.AutomaticLabel(getenv)
	}
	return languageName(corespell.Language(setting))
}

func (p *Plugin) report(err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, "Spelling: "+err.Error())
	}
}

func (p *Plugin) registerCommands() {
	h := p.h
	hasDocument := func() bool { return h.ActiveDocument() != nil }
	h.AddCommand(plugin.Command{
		ID: ToggleCommand, Title: "Check Spelling as You Type", Category: "Tools",
		Checked: func() bool { return p.enabled && p.missing == "" },
		Run: func() {
			if p.missing != "" {
				p.explainMissing()
				return
			}
			p.setEnabled(!p.enabled)
		},
	})
	h.AddCommand(plugin.Command{
		ID: CheckCommand, Title: "Check Spelling…", Category: "Tools", Keywords: []string{"spell", "spelling", "spellcheck", "typos"},
		Enabled: func() bool { return hasDocument() && (p.ready() || p.enabled && p.missing != "") },
		Run:     p.openWalkthrough,
	})
	h.AddCommand(plugin.Command{
		ID: FolderCommand, Title: "Check Spelling in This Folder", Category: "Tools", Keywords: []string{"spell", "spelling", "spellcheck", "folder"},
		Enabled: func() bool { return h.VaultRoot() != "" },
		Checked: func() bool { return !p.folderOff },
		Run:     func() { p.setFolderCheck(p.folderOff) },
	})
	h.AddCommand(plugin.Command{
		ID: NoteCommand, Title: "Check Spelling in This Note", Category: "Tools", Keywords: []string{"spell", "spelling", "spellcheck", "note"},
		Enabled: func() bool { return markdownNote(h.ActiveDocument()) && !h.ActiveDocument().Buffer().ReadOnly() },
		Checked: func() bool { d := h.ActiveDocument(); return markdownNote(d) && !p.noteSettings(d).off },
		Run: func() {
			if d := h.ActiveDocument(); markdownNote(d) {
				p.setNoteCheck(d, p.noteSettings(d).off)
			}
		},
	})
	h.AddCommand(plugin.Command{ID: LanguageCommand, Title: "Spelling Language…", Category: "Tools", Run: p.pickLanguage})
	h.AddCommand(plugin.Command{ID: DictionaryCommand, Title: "Manage Dictionary…", Category: "Tools", Run: p.manageDictionary})
	h.AddMenuItems(plugin.MenuTools, 10, plugin.Submenu("Spelling",
		plugin.CommandItem(CheckCommand), plugin.CommandItem(ToggleCommand),
		plugin.CommandItem(FolderCommand), plugin.CommandItem(NoteCommand),
		plugin.CommandItem(LanguageCommand), plugin.CommandItem(DictionaryCommand)))
}

func (p *Plugin) registerStatus() {
	h := p.h
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "spell.count", Side: plugin.SideRight, Priority: plugin.StatusPrioritySpelling, Reserve: "Spelling: OK",
		Text:    p.countText,
		OnClick: func() { h.RunCommand(CheckCommand) },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "spell.language", Side: plugin.SideRight, Priority: plugin.StatusPriorityProofingLanguage,
		Text: func() string {
			if d := h.ActiveDocument(); !p.enabled || d == nil || h.ActiveViewID(d) != "" || codeFile(d) {
				return ""
			}
			if p.missing != "" {
				return string(p.missing)
			}
			return string(p.checker.Language())
		},
		OnClick: p.pickLanguage,
	})
}

func (p *Plugin) countText() string {
	p.hub.Adopt(p.h, ID)
	d := p.h.ActiveDocument()
	if !p.enabled || d == nil || p.h.ActiveViewID(d) != "" || codeFile(d) {
		return ""
	}
	switch {
	case p.missing != "" && p.lookingUp:
		return "Spelling: …"
	case p.missing != "":
		return "Spelling: no " + languageName(p.missing) + " dictionary"
	case p.loadError != "":
		return "Spelling: unavailable"
	case !p.ready():
		return "Spelling: …"
	}
	if why := p.skipReason(d); why != "" {
		return "Spelling: " + why
	}
	if n := p.problemCount(d); n == 0 && !p.checked(d) {
		return "Spelling: …"
	}
	if n := p.problemCount(d); n > 0 {
		return fmt.Sprintf("Spelling: %d", n)
	}
	return "Spelling: OK"
}

func (p *Plugin) pickLanguage() {
	current := p.setting
	if current == "" {
		current = settings.LanguageAuto
	}
	var items []plugin.PickItem
	for _, setting := range settings.Languages {
		detail := setting
		if setting == settings.LanguageAuto {
			detail = "from the system language, " + string(corespell.LocaleLanguage(p.h.Getenv))
		}
		items = append(items, plugin.PickItem{Label: settingLabel(setting, p.h.Getenv), Detail: detail, Current: setting == current, Data: setting})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Spelling Language", Placeholder: "Choose the dictionary language", Items: items,
		OnAccept: func(item plugin.PickItem) { p.setLanguage(item.Data.(string)) },
	})
}

type misspelling struct {
	line int
	corespell.Misspelling
}

func (m misspelling) textRange() buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: m.line, Col: m.Start}, End: buffer.Pos{Line: m.line, Col: m.End}}
}

func (p *Plugin) misspellingAt(d plugin.Document, pos buffer.Pos) (misspelling, bool) {
	if !p.checks(d) {
		return misspelling{}, false
	}
	st := p.state(d)
	if pos.Line < 0 || pos.Line >= len(st.entries) {
		return misspelling{}, false
	}
	for _, m := range p.ensureChecked(d, st, pos.Line) {
		if m.Start <= pos.Col && pos.Col <= m.End && !p.hiddenWhileTyping(d, pos.Line, m) {
			return misspelling{line: pos.Line, Misspelling: m}, true
		}
	}
	return misspelling{}, false
}

const noSuggestions = "no suggestions"

func (p *Plugin) problem(m misspelling) proofing.Problem {
	top, learned := p.cachedSuggestions()[m.Word]
	problem := proofing.Problem{
		Kind: proofing.Spelling, Range: m.textRange(), Excerpt: m.Word,
		Message: "Not in the dictionary", Suggestion: top, HasFix: true,
	}
	if learned && top == "" {
		problem.Message += " · " + noSuggestions
		problem.HasFix = false
	}
	return problem
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	m, ok := p.misspellingAt(d, pos)
	if !ok {
		return plugin.Hover{}, false
	}
	problem := p.problem(m)
	problem.Message = "“" + m.Word + "” is not in the dictionary"
	suggestions := p.checker.Suggest(m.Word, 3)
	if len(suggestions) == 0 {
		problem.Message += " (" + noSuggestions + ")"
		problem.Suggestion, problem.HasFix = "", false
	} else {
		problem.Suggestion = joinWords(suggestions)
	}
	return p.hub.Hover(problem), true
}

func joinWords(words []string) string {
	out := ""
	for i, w := range words {
		if i > 0 {
			out += ", "
		}
		out += w
	}
	return out
}

func codeFile(d plugin.Document) bool {
	lang := d.Markdown().Language()
	return lang != markdown.LanguageMarkdown && lang != markdown.LanguageText
}
