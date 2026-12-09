package themestudio

import (
	"math/rand/v2"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const ID = "themestudio"

const (
	cmdOpen   = ID + ".open"
	cmdNew    = ID + ".new"
	cmdImport = ID + ".import"
	cmdToggle = ID + ".toggle-dark-light"
	cmdRandom = ID + ".random-pride"
)

type Plugin struct {
	h        plugin.Host
	activeID string
	studio   *studio
	pick     func(n int) int
}

func New() *Plugin { return &Plugin{pick: rand.IntN} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Theme Studio", Description: "Build, preview and manage colour themes, including your own flag"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.activeID = h.Theme().ID
	h.AddThemeListener(func(t *theme.Theme) { p.activeID = t.ID })
	p.command(cmdOpen, "Open Studio…", func() { p.openStudio(nil) })
	p.command(cmdNew, "New Theme…", func() { p.openStudio((*studio).startNewTheme) })
	p.command(cmdImport, "Import Theme…", func() { p.openStudio((*studio).startImport) })
	p.command(cmdToggle, "Toggle Dark/Light", p.toggleDarkLight, "f9")
	p.command(cmdRandom, "Random Pride Theme", p.randomPrideTheme)
	h.AddMenuItems(plugin.MenuView, 50,
		plugin.MenuItem{Command: cmdOpen, Title: "Theme Studio…"},
		plugin.MenuItem{Command: cmdToggle, Title: "Toggle Dark/Light Theme"},
	)
	h.AddMenuItems(plugin.MenuTools, 30, plugin.Submenu("Themes",
		plugin.MenuItem{Command: cmdNew, Title: "New Theme…"},
		plugin.MenuItem{Command: cmdImport, Title: "Import Theme…"},
		plugin.MenuItem{Command: cmdRandom, Title: "Random Pride Theme"},
	))
}

func (p *Plugin) command(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: "Theme", Keys: keys, Run: run})
}

func (p *Plugin) say(level plugin.ToastLevel, text string) {
	p.h.Toast(level, text)
}

func (p *Plugin) fail(action string, err error) bool {
	if err != nil {
		p.say(plugin.ToastError, action+": "+firstLine(err.Error()))
	}
	return err != nil
}

func (p *Plugin) activate(t *theme.Theme) bool {
	if p.fail("Theme", p.h.SetTheme(t.ID, true)) {
		return false
	}
	p.h.SetStatusMessage("Theme: " + t.Name)
	return true
}

func (p *Plugin) toggleDarkLight() {
	current, ok := p.h.Themes().Get(p.activeID)
	if !ok {
		current = p.h.Theme()
	}
	other, ok := p.h.Themes().Counterpart(current.ID)
	if !ok {
		p.offerCounterpart(current, func(created *theme.Theme) { p.activate(created) })
		return
	}
	p.tryForSession(other)
}

func (p *Plugin) tryForSession(t *theme.Theme) {
	if p.fail("Theme", p.h.SetTheme(t.ID, false)) {
		return
	}
	p.h.SetStatusMessage("Theme: " + t.Name)
	p.h.ToastWithAction(plugin.ToastInfo, t.Name+" for this session only · Esc goes back", plugin.ToastAction{Label: "Keep", Run: func() {
		if !p.fail("Theme", p.h.SetTheme(t.ID, true)) {
			p.h.SetStatusMessage("Kept theme " + t.Name)
		}
	}})
}

func (p *Plugin) offerCounterpart(t *theme.Theme, then func(created *theme.Theme)) {
	lib := library{p.h}
	def := lib.counterpartOf(t)
	kind := opposite(t.Dark)
	if lib.exists(def.ID) {
		p.say(plugin.ToastInfo, t.Name+" has no "+kind+" counterpart, and the id "+def.ID+" is already taken")
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "No " + titleCase(kind) + " Counterpart",
		Message: t.Name + " has no " + kind + " counterpart.\nCreate " + def.Name + " from the same stripes?",
		Buttons: []plugin.Button{{Label: "Create " + titleCase(kind) + " Counterpart", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			if choice != 0 {
				return
			}
			created, err := lib.save(def)
			if p.fail("Create counterpart", err) {
				return
			}
			p.say(plugin.ToastSuccess, "Created the theme "+created.Name)
			then(created)
		},
	})
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func opposite(dark bool) string {
	if dark {
		return "light"
	}
	return "dark"
}

func prideCandidates(all []*theme.Theme, current *theme.Theme) []*theme.Theme {
	families := map[string]int{}
	for _, t := range all {
		families[t.Family]++
	}
	var out []*theme.Theme
	for _, t := range all {
		if families[t.Family] == 2 && t.Collection == theme.CollectionPride && t.Dark == current.Dark && t.Family != current.Family {
			out = append(out, t)
		}
	}
	return out
}

func (p *Plugin) randomPrideTheme() {
	candidates := prideCandidates(theme.Builtins(), p.h.Theme())
	if len(candidates) == 0 {
		return
	}
	p.activate(candidates[p.pick(len(candidates))])
}
