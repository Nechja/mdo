package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func TestPluginGutterClicksCarryTheLineAndItsMarks(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	s := tm.WaitFor("FIXME")
	_, row, _ := s.Find("This line is FIXME")
	x, y, ok := s.Find("!")
	if !ok || y != row {
		t.Fatalf("no gutter mark on the FIXME row:\n%s", s.Text())
	}
	tm.Click(x, y)
	tm.WaitFor("gutter click line 5 marks !")
	tm.ExpectText("This line is FIXME broken")
	_, row, _ = s.Find("This is teh first line")
	tm.Click(x, row)
	tm.Type("Z")
	tm.WaitFor("ZA TODO item")
	tm.ExpectNoText("teh first line")
}

func TestPluginGutterMarksShowWithoutLineNumbers(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{config: "[editor]\nline_numbers = false\n"})
	s := tm.WaitFor("! This line is FIXME broken")
	x, y, _ := s.Find("! This line")
	if got := s.Region(x, y-4, 20, 1).Line(0); !strings.HasPrefix(got, "  # Decorations") {
		t.Fatalf("lines without marks are not shifted by the mark column:\n%s", s.Text())
	}
	tm.Click(x, y)
	tm.WaitFor("gutter click line 5 marks !")
}

func TestPluginTreeBadgesMarkFilesAndTheirFolders(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "plain note\n", "sub/Badged.md": "badged\n", "other/Plain.md": "plain\n"})
	tm := startPlugin(t, launch{dir: dir, args: []string{"Note.md"}})
	s := tm.WaitFor("plain note")
	treeRow := func(s interface {
		Find(string) (int, int, bool)
	}, name string) (x, y int, text string) {
		x, y, ok := s.Find(name)
		if !ok {
			t.Fatalf("%s is not in the tree:\n%s", name, tm.Screen().Text())
		}
		return x, y, strings.TrimRight(tm.Screen().Region(0, y, pluginTextX-7, 1).Line(0), " ")
	}
	subX, subY, sub := treeRow(s, "sub")
	if !strings.HasSuffix(sub, "•") {
		t.Fatalf("the folder holding a badged file shows %q", sub)
	}
	if _, _, other := treeRow(s, "other"); strings.Contains(other, "•") {
		t.Fatalf("a folder without badged files shows %q", other)
	}
	tm.Click(subX, subY)
	s = tm.WaitFor("Badged.md")
	if _, _, badged := treeRow(s, "Badged.md"); !strings.HasSuffix(badged, "M") {
		t.Fatalf("the badged file shows %q", badged)
	}
}

func TestPluginFocusListenersHearTheTerminal(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginEvents(tm)
	tm.Blur()
	tm.WaitFor("app blurred")
	tm.Focus()
	tm.WaitFor("app focused")
}

func TestPluginQuitHooksFinishBeforeTheAppExits(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginRun(tm, "testplugin.slow-quit")
	tm.Press("ctrl+q")
	tm.WaitFor("Finishing up")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	expectFile(t, filepath.Join(tm.Dir(), "quit-hook-ran.txt"), "done\n")
}

func TestPluginQuitHooksThatNeverFinishHitTheDeadline(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginRun(tm, "testplugin.stuck-quit")
	began := time.Now()
	tm.Press("ctrl+q")
	tm.WaitFor("Finishing up")
	if code := tm.WaitExit(10 * time.Second); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if waited := time.Since(began); waited < 1500*time.Millisecond {
		t.Fatalf("quit after %v without waiting for the hook", waited)
	}
}

func TestPluginQuitHooksAreSkippedOnASignal(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginRun(tm, "testplugin.slow-quit")
	if err := syscall.Kill(qa2ProcessIn(t, tm.Dir()), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	tm.WaitExit()
	if _, err := os.Stat(filepath.Join(tm.Dir(), "quit-hook-ran.txt")); err == nil {
		t.Fatal("a signal quit waited for the plugin's quit hook")
	}
}

func TestPluginDecoratorsMayAskWhereTheCursorIs(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	tm.Type("WHERE ")
	tm.Press("right")
	s := tm.WaitFor("cursor at ")
	if x, y, _ := s.Find("cursor at "); y != pluginFirstRow || x < pluginTextX {
		t.Fatalf("annotation at %d,%d:\n%s", x, y, s.Text())
	}
	quit(t, tm)
}

func TestPluginHiddenViewsStayOffWelcomeAndTheViewMenu(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{})
	s := tm.WaitFor("Test Grid")
	if s.Contains("Hidden Grid") || s.Contains("A view only commands open") {
		t.Fatalf("a hidden view is listed on Welcome:\n%s", s.Text())
	}
	quit(t, tm)

	tm = startPlugin(t, launch{args: []string{".", "projects/Budget.md"}, cols: 150})
	tm.WaitFor("# Budget")
	pluginClickMenu(t, tm, "View")
	tm.WaitFor("Open As")
	tm.ClickText("Open As")
	s = tm.WaitFor("Test Grid")
	if s.Contains("Hidden Grid") {
		t.Fatalf("a hidden view is in View > Open As:\n%s", s.Text())
	}
	tm.Press("esc", "esc")
	tm.WaitGone("Open As")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(pluginBudgetTableLine)
	tm.Press("enter")
	tm.WaitFor("Ln 7, Col 1")
	pluginRun(tm, "testplugin.open-hidden-grid")
	tm.WaitFor("Cell A2")
	quit(t, tm)
}

func TestPluginMenusShownLaterKeepTheirDeclaredPlace(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{cols: 150})
	s := tm.Screen()
	if bar := s.Line(0); strings.Contains(bar, "Late") || !strings.Contains(bar, " Test   Panic") {
		t.Fatalf("menu bar before the late menu: %q", bar)
	}
	pluginRun(tm, "testplugin.show-late-menu")
	s = tm.WaitForFunc("the late menu", func(s *rig.Screen) bool { return strings.Contains(s.Line(0), "Late") })
	if bar := s.Line(0); !strings.Contains(bar, " Test   Late   Panic") || !strings.Contains(bar, "Help") {
		t.Fatalf("the late menu is not in its declared slot: %q", bar)
	}
	pluginClickMenu(t, tm, "Late")
	s = tm.WaitFor("Show the Late Menu")
	if _, y, _ := s.Find("Show the Late Menu"); !strings.Contains(s.Line(y), "Gutter Click") {
		t.Fatalf("a command item's own shortcut label is not shown: %q", s.Line(y))
	}
	tm.ClickText("Late Item")
	tm.WaitFor("late item ran")
	quit(t, tm)
}
