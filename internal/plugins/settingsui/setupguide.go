package settingsui

import (
	"path"
	"path/filepath"
	"slices"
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
	stepLook
	stepLanguage
	stepHistory
	stepCopy
	stepDaily
	guideSteps
)

var stepLabels = [guideSteps]string{"Notes folder", "Look", "Language", "Version history", "Extra copy", "Daily notes"}

const (
	choiceAnother = "another"
	choiceNotNow  = "not-now"
	choiceCopy    = "copy"
	choiceMore    = "more"
	choiceOn      = "on"
	choiceOff     = "off"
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
	g.choices[stepLook] = g.lookChoices()
	g.picked[stepLook] = g.currentLook()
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

func (g *guide) lookTheme(dark bool) *theme.Theme {
	current := g.h.Themes().GetOrDefault(g.h.Settings().Theme)
	if current.Dark == dark {
		return current
	}
	if twin, ok := g.h.Themes().Get(theme.CounterpartID(current.ID, dark)); ok && twin.Dark == dark {
		return twin
	}
	for _, id := range []string{theme.CounterpartID(theme.DefaultID, dark), "midnight", "paper"} {
		if t, ok := g.h.Themes().Get(id); ok && t.Dark == dark {
			return t
		}
	}
	return current
}

func (g *guide) lookChoices() []guideChoice {
	dark, light := g.lookTheme(true), g.lookTheme(false)
	return []guideChoice{
		{value: dark.ID, label: "Dark (" + dark.Name + ")", help: "Light text on a dark background. More themes are in View ▸ Appearance."},
		{value: light.ID, label: "Light (" + light.Name + ")", help: "Dark text on a light background, like paper. More themes are in View ▸ Appearance."},
	}
}

func (g *guide) currentLook() int {
	if g.h.Themes().GetOrDefault(g.h.Settings().Theme).Dark {
		return 0
	}
	return 1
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
	case stepLook:
		if t, ok := g.h.Themes().Get(g.value(stepLook)); ok {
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
	if look := g.value(stepLook); g.applies(stepLook) && look != g.h.Settings().Theme {
		if err := g.h.SetTheme(look, true); err != nil {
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
	intro := "A few quick choices. Each one is already set: Enter keeps it, ← → changes it."
	if g.first {
		intro = "A few quick choices. Each one is already set: Enter keeps it, ← → changes it, Esc skips."
	}
	if c.Icons().Kind() == icons.KindASCII {
		intro = strings.ReplaceAll(intro, "← →", "Left/Right")
	}
	y := 0
	for _, line := range widget.WrapText(intro, w-2) {
		c.Text(1, y, line, p.muted)
		y++
	}
	y++
	labelW := 18
	for s := guideStep(0); s < guideSteps; s++ {
		g.drawStep(c, p, s, y, labelW, focused)
		y++
	}
	y++
	helpH := max(1, h-y-2)
	for i, line := range widget.WrapText(g.helpText(), w-2) {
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
	end := x + draw.TextWidth(left) + c.TextTruncated(x+draw.TextWidth(left), y, room, choice.fitted(room), valueSt)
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
