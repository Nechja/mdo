package e2e

import (
	"testing"
	"time"

	"mdoffice/internal/core/theme"
)

func TestUJSessionThemeEscGoesBackToTheSavedTheme(t *testing.T) {
	t.Parallel()
	registry := theme.NewRegistry()
	saved, _ := registry.Get(chromeDark)
	next := registry.Next(chromeDark)
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("f8")
	chromeStatusHas(tm, "◐ "+next.Name)
	tm.WaitFor("Esc or Shift+F8 goes back")
	tm.Press("esc")
	chromeStatusHas(tm, "◐ "+saved.Name)
	quit(t, tm)
}

func TestUJSessionThemeEscLaterLeavesTheThemeAlone(t *testing.T) {
	t.Parallel()
	light, _ := theme.NewRegistry().Get("rainbow-light")
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("f9")
	chromeStatusHas(tm, "◐ "+light.Name)
	tm.WaitFor("for this session only")
	tm.WaitGone("for this session only", 10*time.Second)
	tm.Press("esc")
	tm.WaitStable(200 * time.Millisecond)
	chromeStatusHas(tm, "◐ "+light.Name)
	quit(t, tm)
}
