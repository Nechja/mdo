package testplugin

import (
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const (
	quitHookMarker = "quit-hook-ran.txt"
	quitHookDelay  = 700 * time.Millisecond
	badgedFile     = "Badged.md"
)

type quitMode int

const (
	quitPromptly quitMode = iota
	quitSlowly
	quitNever
)

func (p *Plugin) registerLifecycle() {
	p.h.AddDecorator(func(d plugin.Document, line int) plugin.LineDecorations {
		if !strings.Contains(d.Buffer().Line(line), "WHERE") {
			return plugin.LineDecorations{}
		}
		x, y, ok := p.h.CursorScreenPosition()
		if !ok {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{EndOfLine: []plugin.Annotation{{Text: "cursor at " + strconv.Itoa(x) + "," + strconv.Itoa(y), Role: theme.TextMuted}}}
	})
	p.h.AddFocusListener(func(focused bool) {
		if focused {
			p.events.add("app focused")
		} else {
			p.events.add("app blurred")
		}
	})
	p.h.AddGutterClickHandler(func(c plugin.GutterClick) bool {
		if len(c.Marks) == 0 {
			return false
		}
		glyphs := make([]string, len(c.Marks))
		for i, m := range c.Marks {
			glyphs[i] = m.Glyph
		}
		p.h.SetStatusMessage("gutter click line " + strconv.Itoa(c.Line+1) + " marks " + strings.Join(glyphs, ""))
		return true
	})
	p.h.AddTreeDecorator(func() map[string]plugin.TreeBadge {
		return map[string]plugin.TreeBadge{
			path.Join(p.h.VaultRoot(), "sub", badgedFile): {Letter: "M", Role: theme.GutterWarning},
		}
	})
	lateMenu := false
	p.h.ShowMenuWhen("Late", func() bool { return lateMenu })
	p.command("show-late-menu", "Show the Late Menu", func() {
		if !lateMenu {
			lateMenu = true
			p.h.AddMenuItems("Late", 10, plugin.ActionItem("Late Item", func() { p.h.SetStatusMessage("late item ran") }),
				plugin.MenuItem{Command: ID + ".show-late-menu", Shortcut: "Gutter Click"})
		}
	})
	p.command("slow-quit", "Make Quitting Wait for the Plugin", func() { p.quit = quitSlowly })
	p.command("stuck-quit", "Make the Plugin Never Finish Quitting", func() { p.quit = quitNever })
	p.h.AddQuitHook(func(done func()) {
		switch p.quit {
		case quitPromptly:
			done()
		case quitSlowly:
			p.h.After(quitHookDelay, func() {
				_ = os.WriteFile(filepath.Join(p.h.VaultRoot(), quitHookMarker), []byte("done\n"), 0o644)
				done()
			})
		}
	})
}
