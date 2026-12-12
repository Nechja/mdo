package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const (
	pluginCrashToast = "Plugin Test Panic crashed and was disabled"
	fragileNote      = "# Fragile\n\nA fragile word and teh typo.\n"
)

func pluginFragile(t testing.TB) *rig.Term {
	t.Helper()
	tm := startPlugin(t, launch{
		dir:  vaultWith(t, map[string]string{"Fragile.md": fragileNote}),
		args: []string{"Fragile.md"},
	})
	tm.WaitFor("panic plugin alive")
	tm.WaitFor("# Fragile")
	return tm
}

func pluginExpectIsolated(t testing.TB, tm *rig.Term, panicText string) {
	t.Helper()
	tm.WaitFor(pluginCrashToast)
	s := tm.WaitGone("panic plugin alive")
	if strings.Contains(s.Line(0), " Panic ") || !strings.Contains(s.Line(0), " Test ") {
		t.Fatalf("menu bar after the crash: %q", s.Line(0))
	}
	tm.ExpectStyleAt("fragile", func(c rig.Cell) bool { return c.Underline == rig.UnderlineNone })
	tm.ExpectStyleAt("teh", func(c rig.Cell) bool { return c.Underline == rig.UnderlineCurly })
	tm.Press("f5")
	tm.WaitFor("global 1 editor 0")
	tm.Press("f9")
	tm.WaitFor("Command id")
	tm.Type("testpanic.crash-command")
	tm.WaitFor("Unknown command testpanic.crash-command")
	tm.Press("esc")
	tm.WaitGone("Command id")
	tm.Press("ctrl+end")
	tm.Type("still editing")
	tm.WaitFor("still editing")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Fragile.md")
	if got := readFile(t, filepath.Join(tm.Dir(), "Fragile.md")); !strings.HasSuffix(got, "still editing\n") {
		t.Fatalf("the editor did not keep working after the crash: %q", got)
	}
	tm.WaitForFunc("the panic and its stack in the log file", func(*rig.Screen) bool {
		data, err := os.ReadFile(filepath.Join(tm.ConfigDir(), "mdo.log"))
		log := string(data)
		return err == nil && strings.Contains(log, "plugin testpanic panicked") && strings.Contains(log, panicText) && strings.Contains(log, "goroutine ")
	})
	quit(t, tm)
}

func TestPluginPanicIsolation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		trigger func(tm *rig.Term)
		panic   string
	}{
		{"Command", func(tm *rig.Term) { pluginRun(tm, "testpanic.crash-command") }, "command exploded"},
		{"BackgroundWork", func(tm *rig.Term) { pluginRun(tm, "testpanic.crash-async-work") }, "background work exploded"},
		{"WorkCompletion", func(tm *rig.Term) { pluginRun(tm, "testpanic.crash-async-done") }, "completion exploded"},
		{"Timer", func(tm *rig.Term) { pluginRun(tm, "testpanic.crash-timer") }, "timer exploded"},
		{"OverlayDraw", func(tm *rig.Term) { pluginRun(tm, "testpanic.crash-overlay") }, "overlay exploded while drawing"},
		{"MenuAction", func(tm *rig.Term) {
			pluginClickMenu(t, tm, "Panic")
			tm.WaitFor("Crash in a Menu Action")
			tm.ClickText("Crash in a Menu Action")
		}, "menu action exploded"},
		{"Decorator", func(tm *rig.Term) {
			tm.Press("ctrl+end")
			tm.Type("KABOOM")
			tm.Press("enter")
		}, "decorator exploded on KABOOM"},
		{"PanelDraw", func(tm *rig.Term) {
			pluginRun(tm, "testpanic.show-panel")
			tm.WaitFor("Fragile panel is intact")
			pluginRun(tm, "testpanic.arm-panel")
			tm.WaitGone("Fragile panel is intact")
		}, "panel exploded while drawing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tm := pluginFragile(t)
			tm.ExpectStyleAt("fragile", func(c rig.Cell) bool { return c.Underline != rig.UnderlineNone })
			c.trigger(tm)
			pluginExpectIsolated(t, tm, c.panic)
		})
	}
}
