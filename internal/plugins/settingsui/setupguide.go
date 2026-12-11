package settingsui

import (
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/settings"
	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	guideCommand      = "settingsui.setup-guide"
	guideFirstCommand = "settingsui.setup-guide-first"
	copyFolderCommand = "git.copy-folder"
	setUpBackup       = "git.setup-backup"
	notesFolderName   = "Notes"
	dailyOption       = "daily"
	defaultDailyDir   = "journal"
)

type guideStep int

const (
	stepFolder guideStep = iota
	stepShade
	stepGroup
	stepTheme
	stepLanguage
	stepHistory
	stepCopy
	stepDaily
	stepAI
	guideSteps
)

var stepLabels = [guideSteps]string{"Notes folder", "Light or Dark", "Theme group", "Theme", "Language", "Version history", "Extra copy", "Daily notes", "Writing help (AI)"}

var themeSteps = []guideStep{stepShade, stepGroup, stepTheme}

const (
	choiceAnother = "another"
	choiceNotNow  = "not-now"
	choiceCopy    = "copy"
	choiceMore    = "more"
	choiceOn      = "on"
	choiceOff     = "off"
	choiceDark    = "dark"
	choiceLight   = "light"
	aiSetupHint   = "Tools ▸ AI Setup…"
)

type guideChoice struct {
	value string
	label string
	note  string
	help  string
}

func (c guideChoice) text() string {
	if c.note == "" {
		return c.label
	}
	return c.label + " (" + c.note + ")"
}

func (c guideChoice) fitted(width int) string {
	if draw.TextWidth(c.text()) <= width || c.note == "" {
		return c.text()
	}
	room := width - draw.TextWidth(" ("+c.note+")") - 1
	runes := []rune(c.label)
	for len(runes) > 0 && draw.TextWidth(string(runes)) > room {
		runes = runes[1:]
	}
	return "…" + string(runes) + " (" + c.note + ")"
}

type guide struct {
	h     plugin.Host
	first bool
	close func()

	choices [guideSteps][]guideChoice
	picked  [guideSteps]int
	touched [guideSteps]bool
	at      int
	other   string

	start   *theme.Theme
	groups  []theme.Group
	ai      *plugin.LocalAI
	servers []plugin.LocalServer
	looking bool

	buttons widget.Buttons
	done    bool
}

var (
	_ plugin.Component = (*guide)(nil)
	_ plugin.Canceller = (*guide)(nil)
)

func (p *Plugin) openGuide(first bool) {
	if p.guideHandle != nil && p.guideHandle.Open() {
		return
	}
	g := newGuide(p.h, first)
	title := "Setup Guide"
	if first {
		title = "Welcome to MDO"
	}
	p.guideHandle = p.h.OpenOverlay(plugin.Overlay{
		Component: g, Title: title, Modal: true, Measure: measureGuide,
		OnClose: func() {
			p.guideHandle = nil
			if !g.done {
				g.skip()
			}
		},
	})
	g.close = p.guideHandle.Close
}

func measureGuide(maxW, maxH int) (w, h int) {
	return min(maxW, 76), min(maxH, 15)
}

func newGuide(h plugin.Host, first bool) *guide {
	g := &guide{h: h, first: first}
	g.buttons.Items = []plugin.Button{{Label: "Skip: Use the Defaults"}, {Label: "Finish", Default: true}}
	if !first {
		g.buttons.Items[0].Label = "Cancel"
	}
	g.buttons.SetFocused(1)
	g.buttons.OnPress = func(i int) {
		if i == 1 {
			g.finish()
			return
		}
		g.Cancel()
	}
	g.choices[stepFolder] = g.folderChoices()
	g.picked[stepFolder] = g.defaultFolder()
	g.start = h.Themes().GetOrDefault(h.Settings().Theme)
	g.choices[stepShade] = shadeChoices()
	if !g.start.Dark {
		g.picked[stepShade] = 1
	}
	g.refreshThemes(g.start)
	g.choices[stepLanguage] = g.languageChoices()
	g.picked[stepLanguage] = max(0, slices.Index(settings.Languages, h.Settings().Spell.Language))
	g.choices[stepHistory] = []guideChoice{
		{value: choiceOn, label: "On: keeps earlier versions of each note", help: "MDO keeps earlier versions of each note on this computer, so you can go back to one with Compare with Previous Version… in the Edit menu."},
		{value: choiceOff, label: "Off: no earlier versions are kept", help: "Only the latest version of each note is kept. You can turn this on later in Preferences."},
	}
	if !h.Settings().History.Enabled {
		g.picked[stepHistory] = 1
	}
	g.refreshFolderSteps()
	g.findLocalAI()
	return g
}

func (g *guide) value(s guideStep) string {
	list := g.choices[s]
	if len(list) == 0 {
		return ""
	}
	return list[min(g.picked[s], len(list)-1)].value
}

func (g *guide) openRoot() string { return filepath.Clean(g.h.VaultRoot()) }

func (g *guide) holdsNotes() bool {
	root := g.h.VaultRoot()
	if root == "" || settings.HomeLike(root, g.h.Getenv) || g.h.CodeProject() {
		return false
	}
	return slices.ContainsFunc(g.h.Files(), func(f string) bool { return strings.EqualFold(path.Ext(f), ".md") })
}

func (g *guide) configuredRoot() string {
	root := strings.TrimSpace(g.h.Settings().Vault.Root)
	if root == "" {
		return ""
	}
	return filepath.Clean(plugin.ExpandHome(g.h, root))
}

func (g *guide) suggestedRoot() string {
	home := plugin.HomeDir(g.h)
	if home == "" {
		return ""
	}
	return filepath.Join(home, notesFolderName)
}

func (g *guide) exists(dir string) bool {
	info, err := g.h.FS().Stat(dir)
	return err == nil && info.IsDir()
}

func (g *guide) folderChoice(dir, why string) guideChoice {
	c := guideChoice{value: dir, label: plugin.ShortPath(g.h, dir), note: why, help: "MDO opens this folder when you start it from your home folder."}
	if !g.exists(dir) {
		c.note = "new folder"
		c.help = "MDO creates this folder when you press Finish, and opens it when you start MDO from your home folder."
	}
	return c
}

func (g *guide) folderChoices() []guideChoice {
	var out []guideChoice
	add := func(dir, why string) {
		if dir == "" || slices.ContainsFunc(out, func(c guideChoice) bool { return c.value == dir }) {
			return
		}
		out = append(out, g.folderChoice(dir, why))
	}
	add(g.configuredRoot(), "your notes folder")
	if g.holdsNotes() {
		add(g.openRoot(), "this folder")
	}
	add(g.suggestedRoot(), "")
	add(g.other, "")
	return append(out, guideChoice{value: choiceAnother, label: "Another folder…", help: "Press Enter to type the folder where your notes are. Tab completes folder names."})
}

func (g *guide) defaultFolder() int {
	want := g.configuredRoot()
	if want == "" && g.holdsNotes() {
		want = g.openRoot()
	}
	if want == "" {
		want = g.suggestedRoot()
	}
	return max(0, slices.IndexFunc(g.choices[stepFolder], func(c guideChoice) bool { return c.value == want }))
}

func (g *guide) chosenRoot() string {
	if v := g.value(stepFolder); v != choiceAnother {
		return v
	}
	return ""
}

func shadeChoices() []guideChoice {
	return []guideChoice{
		{value: choiceDark, label: "Dark", help: "Light text on a dark background."},
		{value: choiceLight, label: "Light", help: "Dark text on a light background, like paper."},
	}
}

func (g *guide) dark() bool { return g.value(stepShade) != choiceLight }

func (g *guide) inShade(t *theme.Theme, dark bool) *theme.Theme {
	if t == nil || t.Dark == dark {
		return t
	}
	if twin, ok := g.h.Themes().Counterpart(t.ID); ok && twin.Dark == dark {
		return twin
	}
	return nil
}

func (g *guide) themeGroups(dark bool) []theme.Group {
	var out []theme.Group
	for _, group := range theme.Grouped(g.h.Themes().List()) {
		var themes []*theme.Theme
		for _, t := range group.Themes {
			if t = g.inShade(t, dark); t != nil && !slices.Contains(themes, t) {
				themes = append(themes, t)
			}
		}
		if len(themes) > 0 {
			out = append(out, theme.Group{Collection: group.Collection, Themes: themes})
		}
	}
	return out
}

var groupHelp = map[string]string{
	theme.CollectionCore:          "MDO's own themes, each with its own colours and mood.",
	theme.CollectionPride:         "Pride flag colours, one theme per flag.",
	theme.CollectionClassic:       "Quiet, familiar themes.",
	theme.CollectionAccessibility: "Strong contrast that is easier to read.",
	theme.CollectionMine:          "Themes you made in Theme Studio.",
}

func groupChoice(group theme.Group) guideChoice {
	help, ok := groupHelp[group.Collection]
	if !ok {
		help = "Themes from the " + group.Collection + " collection."
	}
	return guideChoice{value: group.Collection, label: group.Collection, note: strconv.Itoa(len(group.Themes)), help: help + " More themes and your own are in View ▸ Appearance."}
}

func (g *guide) refreshThemes(prefer *theme.Theme) {
	dark := g.dark()
	prefer = g.inShade(prefer, dark)
	group := g.value(stepGroup)
	if prefer != nil {
		group = theme.CollectionOf(prefer)
	}
	g.groups = g.themeGroups(dark)
	g.choices[stepGroup] = nil
	for _, grp := range g.groups {
		g.choices[stepGroup] = append(g.choices[stepGroup], groupChoice(grp))
	}
	at := slices.IndexFunc(g.groups, func(grp theme.Group) bool { return grp.Collection == group })
	if at < 0 {
		prefer = g.h.Themes().Default(dark)
		at = max(0, slices.IndexFunc(g.groups, func(grp theme.Group) bool { return grp.Collection == theme.CollectionOf(prefer) }))
	}
	g.picked[stepGroup] = at
	g.refreshThemeList(prefer)
}

func (g *guide) refreshThemeList(prefer *theme.Theme) {
	g.choices[stepTheme], g.picked[stepTheme] = nil, 0
	if len(g.groups) == 0 {
		return
	}
	for i, t := range g.groups[min(g.picked[stepGroup], len(g.groups)-1)].Themes {
		g.choices[stepTheme] = append(g.choices[stepTheme], guideChoice{value: t.ID, label: t.Name, help: "This is how MDO looks with " + t.Name + ". Change it any time in View ▸ Appearance."})
		if prefer != nil && t.ID == prefer.ID {
			g.picked[stepTheme] = i
		}
	}
}

func (g *guide) chosenTheme() *theme.Theme {
	if t, ok := g.h.Themes().Get(g.value(stepTheme)); ok {
		return t
	}
	return nil
}

func (g *guide) themeTouched() bool {
	return slices.ContainsFunc(themeSteps, func(s guideStep) bool { return g.touched[s] })
}

func (g *guide) findLocalAI() {
	g.ai = plugin.LocalAIOf(g.h)
	g.looking = g.ai.Find != nil
	g.refreshAI()
	if !g.looking {
		return
	}
	g.ai.Find(func(found []plugin.LocalServer) {
		g.looking, g.servers = false, found
		if g.done {
			return
		}
		g.refreshAI()
		g.h.Redraw()
	})
}

func (g *guide) refreshAI() {
	was := g.value(stepAI)
	off := guideChoice{value: choiceOff, label: "Off", help: "The guide does not set up an AI model. You can do it later in " + aiSetupHint}
	switch {
	case g.looking:
		off.label = "Off · looking for an AI server on this computer…"
	case len(g.servers) == 0 || g.ai.Use == nil:
		off.label = "Off · set up later in " + aiSetupHint
		off.help = "No AI server is running on this computer. Ollama, LM Studio and llama.cpp work when they run on this computer; set one up later in " + aiSetupHint
	}
	list := []guideChoice{off}
	if !g.looking && g.ai.Use != nil {
		for _, server := range g.servers {
			list = append(list, guideChoice{value: server.BaseURL, label: "Use " + server.Name + " on this computer",
				help: "Grammar checks use " + server.Model + " on " + server.Name + ". Your text stays on this computer. Change it later in " + aiSetupHint})
		}
	}
	g.choices[stepAI], g.picked[stepAI] = list, 0
	if i := slices.IndexFunc(list, func(c guideChoice) bool { return c.value == was }); i >= 0 {
		g.picked[stepAI] = i
	}
}

func (g *guide) chosenServer() (plugin.LocalServer, bool) {
	v := g.value(stepAI)
	i := slices.IndexFunc(g.servers, func(s plugin.LocalServer) bool { return s.BaseURL == v })
	if v == choiceOff || i < 0 || g.ai.Use == nil {
		return plugin.LocalServer{}, false
	}
	return g.servers[i], true
}

func (g *guide) languageChoices() []guideChoice {
	out := make([]guideChoice, len(settings.Languages))
	for i, l := range settings.Languages {
		if l != settings.LanguageAuto {
			out[i] = guideChoice{value: l, label: corespell.LanguageName(corespell.Language(l)), help: "Spelling is checked in this language."}
			continue
		}
		lang := corespell.LocaleLanguage(g.h.Getenv)
		c := guideChoice{value: l, label: fromSystem(corespell.NativeName(lang)),
			help: "Spelling and dates follow the language your computer uses."}
		if !corespell.Spellable(lang) {
			c.label += " · no dictionary"
			c.help = "There is no spelling dictionary for " + corespell.NativeName(lang) + " on this computer, so spelling is not checked. Dates still follow your system."
		}
		out[i] = c
	}
	return out
}

func fromSystem(name string) string {
	if strings.HasSuffix(name, ")") {
		return strings.TrimSuffix(name, ")") + ", from your system)"
	}
	return name + " (from your system)"
}

func (g *guide) sameFolder() bool {
	root := g.chosenRoot()
	return root != "" && root == g.openRoot()
}

func (g *guide) copyChoices() []guideChoice {
	out := []guideChoice{{value: choiceNotNow, label: "Not now", help: "You can do this later: Copy to a Folder… in the Command Palette (F1)."}}
	if !g.sameFolder() {
		out[0].help = "Once MDO has opened your notes folder, choose Copy to a Folder… in the Command Palette (F1)."
		return out
	}
	if g.h.CommandEnabled(copyFolderCommand) {
		out = append(out, guideChoice{value: choiceCopy, label: "Copy to a folder…", help: "Keeps a copy of your notes in a folder such as Dropbox, Google Drive or OneDrive. MDO asks which folder after you press Finish."})
	}
	if g.h.CommandEnabled(setUpBackup) {
		out = append(out, guideChoice{value: choiceMore, label: "More…", help: "Other ways to keep a copy of your work. MDO shows them after you press Finish."})
	}
	return out
}

func (g *guide) dailyChoices() []guideChoice {
	if g.sameFolder() {
		if s := suggest(g.h); s.hasDaily {
			found := "Use them: " + folderLabel(s.daily.Folder) + " (" + s.daily.Format + ")"
			return []guideChoice{
				{value: choiceOn, label: found, help: "MDO found dated notes here. Open Today's Note (Alt+Shift+D) adds today's in the same place."},
				{value: choiceOff, label: "Not now", help: "Nothing changes. Open Today's Note still works with its usual folder."},
			}
		}
	}
	return []guideChoice{
		{value: choiceOff, label: "Not now", help: "You can start a daily note any time with Open Today's Note (Alt+Shift+D)."},
		{value: choiceOn, label: "Turn on daily notes", help: "One note per day, kept in " + defaultDailyDir + "/ and named by date. Open it with Open Today's Note (Alt+Shift+D)."},
	}
}

func (g *guide) refreshFolderSteps() {
	for _, s := range []guideStep{stepCopy, stepDaily} {
		was := g.value(s)
		g.choices[s] = map[guideStep]func() []guideChoice{stepCopy: g.copyChoices, stepDaily: g.dailyChoices}[s]()
		g.picked[s] = 0
		if g.touched[s] {
			if i := slices.IndexFunc(g.choices[s], func(c guideChoice) bool { return c.value == was }); i >= 0 {
				g.picked[s] = i
			}
		}
	}
}

func (g *guide) HandleKey(e plugin.KeyEvent) bool {
	if g.at == int(guideSteps) {
		switch e.Key {
		case "up", "shift+tab":
			g.at--
		case "down":
			g.at = 0
		case "esc":
			return false
		default:
			return g.buttons.HandleKey(e)
		}
		return true
	}
	switch e.Key {
	case "up", "shift+tab":
		g.at = max(0, g.at-1)
	case "down", "tab":
		g.at++
	case "left":
		g.cycle(guideStep(g.at), -1)
	case "right", "space":
		g.cycle(guideStep(g.at), 1)
	case "enter":
		if guideStep(g.at) == stepFolder && g.value(stepFolder) == choiceAnother {
			g.askFolder()
			return true
		}
		g.at++
	case "home", "pgup":
		g.at = 0
	case "end", "pgdown":
		g.at = int(guideSteps)
	default:
		return false
	}
	return true
}

func (g *guide) cycle(s guideStep, step int) {
	n := len(g.choices[s])
	if n < 2 {
		return
	}
	g.picked[s] = (g.picked[s] + step + n) % n
	g.touched[s] = true
	switch s {
	case stepShade:
		g.refreshThemes(g.chosenTheme())
	case stepGroup:
		g.refreshThemeList(nil)
	}
	switch s {
	case stepShade, stepGroup, stepTheme:
		if t := g.chosenTheme(); t != nil {
			g.h.PreviewTheme(t)
		}
	case stepFolder:
		g.refreshFolderSteps()
	}
}

func (g *guide) askFolder() {
	initial := ""
	if g.other != "" {
		initial = plugin.ShortPath(g.h, g.other)
	}
	g.h.Prompt(plugin.PromptOptions{
		Title:       "Where Your Notes Live",
		Label:       "Type the folder that holds your notes. Tab completes folder names; a folder that does not exist yet is created when you press Finish.",
		Initial:     initial,
		Placeholder: "e.g. ~/Documents/Notes",
		Validate:    func(v string) string { _, problem := g.typedFolder(v); return problem },
		Complete:    func(v string) []string { return plugin.CompleteFolder(g.h, v) },
		OnAccept: func(v string) {
			dir, problem := g.typedFolder(v)
			if problem != "" {
				return
			}
			g.other = dir
			g.choices[stepFolder] = g.folderChoices()
			g.picked[stepFolder] = slices.IndexFunc(g.choices[stepFolder], func(c guideChoice) bool { return c.value == dir })
			g.touched[stepFolder] = true
			g.refreshFolderSteps()
		},
	})
}

func (g *guide) typedFolder(typed string) (string, string) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", "Type a folder, e.g. ~/Documents/Notes."
	}
	dir := plugin.ExpandHome(g.h, typed)
	if !filepath.IsAbs(dir) {
		return "", "Type the whole path of the folder, starting with ~/ or /."
	}
	dir = filepath.Clean(dir)
	if settings.HomeLike(dir, g.h.Getenv) {
		return "", "Pick a folder for your notes, not your whole home folder."
	}
	if info, err := g.h.FS().Stat(dir); err == nil && !info.IsDir() {
		return "", plugin.ShortPath(g.h, dir) + " is a file, not a folder."
	}
	return dir, ""
}

func (g *guide) HandleMouse(plugin.MouseEvent) bool { return true }

func (g *guide) Cancel() {
	g.close()
}

func (g *guide) skip() {
	g.done = true
	g.h.PreviewTheme(nil)
	if g.first {
		g.h.RecordSetupGuide(settings.SetupGuideSkipped)
		g.h.SetStatusMessage("Setup skipped. Setup Guide… in the Help menu brings it back.")
	}
}

func (g *guide) applies(s guideStep) bool { return g.first || g.touched[s] }

func (g *guide) finish() {
	if g.done {
		return
	}
	root := g.chosenRoot()
	if root == "" {
		g.at = int(stepFolder)
		g.askFolder()
		return
	}
	g.done = true
	g.h.PreviewTheme(nil)
	var problems []string
	if g.applies(stepFolder) && !g.exists(root) {
		if err := g.h.FS().MkdirAll(root); err != nil {
			problems = append(problems, "Could not create "+plugin.ShortPath(g.h, root)+": "+plugin.ErrorReason(err))
			root = ""
		}
	}
	if look := g.chosenTheme(); look != nil && (g.first || g.themeTouched()) && look.ID != g.start.ID {
		if err := g.h.SetTheme(look.ID, true); err != nil {
			problems = append(problems, "Could not change the look: "+plugin.ErrorReason(err))
		}
	}
	err := g.h.UpdateSettings(func(s *settings.Settings) {
		if root != "" && g.applies(stepFolder) && g.configuredRoot() != root {
			s.Vault.Root = filepath.ToSlash(root)
		}
		if g.touched[stepLanguage] {
			s.Spell.Language = g.value(stepLanguage)
		}
		if g.touched[stepHistory] {
			s.History.Enabled = g.value(stepHistory) == choiceOn
		}
		if g.applies(stepDaily) && g.value(stepDaily) == choiceOn && !folderKept(g.h) {
			g.turnOnDaily(s)
		}
		if server, ok := g.chosenServer(); ok {
			g.ai.Use(&s.Grammar, server)
		}
	})
	if err != nil {
		problems = append(problems, "Could not save your choices: "+plugin.ErrorReason(err))
	}
	g.h.RecordSetupGuide(settings.SetupGuideDone)
	next := g.value(stepCopy)
	g.close()
	g.h.ShowWelcome()
	for _, problem := range problems {
		g.h.Toast(plugin.ToastError, problem)
	}
	if root != "" && root != g.openRoot() && g.applies(stepFolder) {
		g.h.Toast(plugin.ToastSuccess, "Your notes folder is "+plugin.ShortPath(g.h, root)+". MDO opens it the next time you start MDO from your home folder.")
	} else if len(problems) == 0 {
		g.h.SetStatusMessage("All set. Setup Guide… in the Help menu changes these later.")
	}
	switch next {
	case choiceCopy:
		g.h.RunCommand(copyFolderCommand)
	case choiceMore:
		g.h.RunCommand(setUpBackup)
	}
}

func (g *guide) turnOnDaily(s *settings.Settings) {
	folder, format := defaultDailyDir, ""
	if g.sameFolder() {
		if found := suggest(g.h); found.hasDaily {
			folder, format = found.daily.Folder, found.daily.Format
		}
	}
	p := s.Plugins[dailyOption]
	if _, set := s.Plugins[dailyOption]; !set {
		p.Enabled = true
	}
	options := map[string]any{}
	for k, v := range p.Options {
		options[k] = v
	}
	options["folder"] = folder
	if format != "" {
		options["format"] = format
	}
	p.Options = options
	s.Plugins[dailyOption] = p
}

func (g *guide) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w < 20 || h < 5 {
		return
	}
	p := newPalette(c)
	c.Fill(c.Bounds(), p.base)
	g.choices[stepLanguage] = g.languageChoices()
	y := 0
	labelW := 21
	for s := guideStep(0); s < guideSteps; s++ {
		g.drawStep(c, p, s, y, labelW, focused)
		y++
	}
	y++
	helpH := max(1, h-y-2)
	for i, line := range widget.WrapText(c.Icons().Label(g.helpText()), w-2) {
		if i >= helpH {
			break
		}
		c.Text(1, y+i, line, p.muted)
	}
	g.buttons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused && g.at == int(guideSteps))
}

func (g *guide) helpText() string {
	if g.at >= int(guideSteps) {
		if g.first {
			return "Finish saves these choices. Skip keeps MDO's own defaults and changes nothing."
		}
		return "Finish saves what you changed. Cancel changes nothing."
	}
	s := guideStep(g.at)
	list := g.choices[s]
	if len(list) == 0 {
		return ""
	}
	return list[min(g.picked[s], len(list)-1)].help
}

func (g *guide) drawStep(c draw.Canvas, p palette, s guideStep, y, labelW int, focused bool) {
	w := c.Width()
	selected := g.at == int(s)
	row := draw.Rect{Y: y, W: w, H: 1}
	st := p.base
	if selected {
		st = p.passive
		if focused {
			st = p.selected
		}
		c.Fill(row, st)
	}
	marker := " "
	if selected {
		marker = ">"
		if c.Icons().Kind() != icons.KindASCII {
			marker = "›"
		}
	}
	c.Text(0, y, marker, st)
	c.TextTruncated(2, y, labelW-2, stepLabels[s], st)
	list := g.choices[s]
	if len(list) == 0 {
		return
	}
	choice := list[min(g.picked[s], len(list)-1)]
	left, right := "  ", "  "
	if len(list) > 1 {
		left, right = "◂ ", " ▸"
		if c.Icons().Kind() == icons.KindASCII {
			left, right = "< ", " >"
		}
	}
	x := labelW
	valueSt := st
	if !selected {
		valueSt = p.accent
	}
	c.Text(x, y, left, st)
	room := max(0, w-x-draw.TextWidth(left)-draw.TextWidth(right)-1)
	end := x + draw.TextWidth(left) + c.TextTruncated(x+draw.TextWidth(left), y, room, c.Icons().Label(choice.fitted(room)), valueSt)
	c.Text(end, y, right, st)
	c.OnMouse(row, func(e draw.MouseEvent) {
		if e.Action != draw.MousePress || e.Button != draw.ButtonLeft {
			return
		}
		g.at = int(s)
		ex, _ := e.X, e.Y
		switch {
		case ex >= x && ex < x+2:
			g.cycle(s, -1)
		case ex >= x+2 && ex <= end+2:
			if s == stepFolder && g.value(stepFolder) == choiceAnother {
				g.askFolder()
				return
			}
			g.cycle(s, 1)
		}
	})
}
