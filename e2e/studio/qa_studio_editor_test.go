package studio

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const qaStudioQuiet = 150 * time.Millisecond

func qaStudioEditEmber(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Args = []string{"README.md"}
	l.Home = userThemeHome(t, map[string]string{"ember.toml": emberTheme})
	tm := start(t, l)
	tm.WaitFor("Markdown Office")
	runFromPalette(tm, "Theme: Open Studio")
	tm.WaitFor("Theme Studio")
	tm.Press("end")
	tm.WaitFor("E edit")
	tm.Press("e")
	tm.WaitFor("#FF5500")
	return tm
}

func qaStudioHexRow(s *rig.Screen) string {
	for _, line := range leftPane(s).Lines() {
		if at := strings.Index(line, "Hex "); at >= 0 {
			return strings.TrimRight(strings.TrimRight(line[at:], " "), "│ ")
		}
	}
	return ""
}

func qaStudioWaitHex(tm *rig.Term, want string) {
	tm.WaitForFunc("the hex row to read "+want, func(s *rig.Screen) bool { return qaStudioHexRow(s) == want })
}

func TestQAStudioStripeButtonsStayReachableInATinyWindow(t *testing.T) {
	t.Parallel()
	tm := qaStudioEditEmber(t, harness.Launch{Cols: 44, Rows: 12})
	for _, label := range []string{"Add", "Remove", "Up", "Down", "Colour"} {
		tm.ExpectText(label)
	}
	tm.ClickText("Add")
	tm.WaitFor("unsaved")
	tm.WaitFor(" 3   ")
	tm.ClickText("Remove")
	tm.WaitGone(" 3   ")
	tm.ClickText("Add")
	tm.WaitFor(" 3   ")

	tm.Resize(40, 10)
	tm.WaitForFunc("the stripe buttons at 40x10", func(s *rig.Screen) bool {
		_, y, ok := s.Find("Colour")
		return strings.HasSuffix(strings.TrimRight(s.Line(1), " "), "╮") && ok && strings.HasSuffix(strings.TrimRight(s.Line(y), " "), "Colour │")
	})
	tm.ClickText("Colour")
	tm.WaitFor("Hex")
	tm.WaitFor(" S ")
	if line := tm.Screen().Line(6); !strings.Contains(line, "OK") || strings.Contains(line, " L ") {
		t.Fatalf("the picker buttons overlap a slider at 40x10: %q", line)
	}
	tm.Press("esc")
	tm.WaitFor("Colour")
	tm.Press("ctrl+s")
	waitFile(tm, themeFile(tm, "ember"), `stripes = ["#ff5500", "#ffaa00", "#ffaa00"]`)
	tm.Press("esc")
	tm.WaitFor("Enter apply")
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}

func TestQAStudioPickerTakesPastedColoursAndKeepsBadInputVisible(t *testing.T) {
	t.Parallel()
	tm := qaStudioEditEmber(t, harness.Launch{})
	tm.Press("enter")
	tm.WaitFor("Flag colours")

	tm.Paste("rgb(10, 20, 30)")
	qaStudioWaitHex(tm, "Hex #0A141E")
	qaStudioWaitPreview(tm, "#0A141E")
	tm.Paste("  #AbC\n")
	qaStudioWaitHex(tm, "Hex #AABBCC")
	tm.Press("ctrl+a")
	tm.Paste("rgba(255 128 0 / 50%)")
	qaStudioWaitHex(tm, "Hex #FF8000")

	tm.Press("ctrl+a")
	tm.Type("#12")
	qaStudioWaitHex(tm, "Hex #12         Use #RGB or #RRGGBB")
	tm.Press("enter")
	tm.WaitStable(qaStudioQuiet)
	if got := qaStudioHexRow(tm.Screen()); got != "Hex #12         Use #RGB or #RRGGBB" {
		t.Fatalf("Enter on a partial colour changed the field to %q", got)
	}
	tm.ExpectText("Flag colours")
	tm.Press("tab", "tab", "tab", "tab", "tab", "tab", "enter")
	tm.WaitStable(qaStudioQuiet)
	tm.ExpectText("Flag colours")
	if got := qaStudioHexRow(tm.Screen()); got != "Hex #12         Use #RGB or #RRGGBB" {
		t.Fatalf("OK on a partial colour changed the field to %q", got)
	}
	tm.Type("3")
	qaStudioWaitHex(tm, "Hex #123")
	qaStudioWaitPreview(tm, "#112233")

	tm.Press("esc")
	waitStripes(tm, "#FF5500", "#FFAA00")
	tm.ExpectNoText("unsaved")
	tm.Press("esc")
	tm.WaitFor("Enter apply")
	tm.ExpectNoText("Discard Changes")
	if file := harness.ReadFile(t, themeFile(tm, "ember")); file != emberTheme {
		t.Fatalf("cancelling the picker rewrote the file:\n%s", file)
	}
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}

func qaStudioWaitPreview(tm *rig.Term, hex string) {
	tm.WaitForFunc("the preview stripe band to show "+hex, func(s *rig.Screen) bool {
		x, _, ok := s.Find("Preview: ")
		if !ok {
			return false
		}
		cols, rows := s.Size()
		return s.Region(x, 0, cols-x, rows).Contains(hex)
	})
}

func TestQAStudioWarnsWhenAnOverriddenBackgroundHidesItsText(t *testing.T) {
	t.Parallel()
	tm := qaStudioEditEmber(t, harness.Launch{})
	tm.Press("ctrl+pgdown")
	tm.WaitFor("Type to filter")
	tm.Type("md.tag")
	tm.Press("down", "enter")
	tm.WaitFor("Reset to derived")
	ember := resolveTheme(t, theme.Definition{ID: "ember", Base: "midnight", Stripes: []string{"#ff5500", "#ffaa00"}})
	derived := ember.Style(theme.MDTag).FG.Hex()

	tm.Press("down", "enter")
	tm.WaitFor("md.tag background")
	tm.Press("ctrl+a")
	tm.Type(derived)
	waitLeft(tm, "md.tag on its own bg is 1.0:1, needs 4.5")
	tm.Press("enter")
	tm.WaitFor("Reset to derived")
	waitLeft(tm, "md.tag on its own bg is 1.0:1, needs 4.5")

	tm.Press("up", "enter")
	tm.WaitFor("md.tag foreground")
	tm.Press("ctrl+a")
	tm.Type("#000000")
	tm.WaitForFunc("the warning to clear while typing", func(s *rig.Screen) bool {
		return !leftPane(s).Contains("on its own bg")
	})
	tm.Press("esc")
	tm.WaitFor("Reset to derived")
	waitLeft(tm, "md.tag on its own bg is 1.0:1, needs 4.5")
	tm.Press("down", "delete")
	tm.WaitForFunc("the warning to clear after the reset", func(s *rig.Screen) bool {
		return !leftPane(s).Contains("on its own bg")
	})
	tm.Press("esc", "esc")
	tm.WaitFor("Filter roles")
	tm.Press("esc")
	tm.WaitFor("Enter apply")
	tm.ExpectNoText("Discard Changes")
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}

func TestQAStudioRoleGroupsFoldAndEscClearsTheFilterFirst(t *testing.T) {
	t.Parallel()
	tm := qaStudioEditEmber(t, harness.Launch{})
	tm.Press("ctrl+pgdown")
	tm.WaitFor("Type to filter")
	ui := func(open bool) string {
		if open {
			return fmt.Sprintf("⌄ UI (%d)", int(theme.MDHeading1))
		}
		return fmt.Sprintf("› UI (%d)", int(theme.MDHeading1))
	}
	waitLeft(tm, ui(true))
	tm.Press("down", "up")
	tm.WaitFor("Left/Right fold group")
	tm.Press("left")
	waitLeft(tm, ui(false))
	waitLeft(tm, "md.h1")
	if leftPane(tm.Screen()).Contains("text.muted") {
		t.Fatal("a folded group still lists its roles")
	}
	tm.Press("enter")
	waitLeft(tm, ui(true))
	waitLeft(tm, "text.muted")
	clickLeft(t, tm, ui(true))
	waitLeft(tm, ui(false))
	clickLeft(t, tm, "⌄ Markdown")
	waitLeft(tm, "› Markdown")
	waitLeft(tm, "code.keyword")

	tm.Type("md.h1")
	waitLeft(tm, "md.h1")
	waitLeft(tm, "⌄ Markdown")
	tm.Press("enter")
	tm.WaitFor("Reset to derived")
	tm.Press("down", "down", "space")
	tm.Press("esc")
	markdownRoles := fmt.Sprintf("Markdown (%d, 1 overridden)", int(theme.CodeKeyword-theme.MDHeading1))
	waitLeft(tm, "⌄ "+markdownRoles)
	tm.Press("esc")
	tm.WaitFor("Filter roles")
	waitLeft(tm, "› "+markdownRoles)
	tm.ExpectNoText("Discard Changes")

	tm.Press("ctrl+pgdown")
	tm.WaitFor("Role overrides")
	waitLeft(tm, "1 overridden")
	tm.Press("down", "down", "down", "down", "delete")
	tm.WaitForFunc("every override reset", func(s *rig.Screen) bool {
		left := leftPane(s)
		return left.Contains("Role overrides") && !left.Contains("1 overridden")
	})
	tm.Press("ctrl+s")
	tm.WaitFor("Saved the theme Ember")
	if file := harness.ReadFile(t, themeFile(tm, "ember")); strings.Contains(file, "roles") {
		t.Fatalf("resetting every override left some in the file:\n%s", file)
	}
	tm.Press("esc")
	tm.WaitFor("Enter apply")
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}

func TestQAStudioPreviewScrollsToTheRoleBeingEdited(t *testing.T) {
	t.Parallel()
	tm := qaStudioEditEmber(t, harness.Launch{Cols: 100, Rows: 20})
	tm.WaitFor("Preview: Ember")
	tm.ExpectText("# Heading 1")
	tm.ExpectNoText("speling")
	tm.Press("ctrl+pgdown")
	tm.WaitFor("Type to filter")
	tm.Type("diag.spelling")
	tm.Press("down", "enter")
	tm.WaitFor("Reset to derived")
	tm.WaitFor("speling")
	tm.Press("esc", "esc")
	tm.WaitFor("Filter roles")
	tm.Type("md.h1")
	tm.Press("down", "enter")
	tm.WaitFor("Reset to derived")
	tm.WaitFor("# Heading 1")
	tm.Press("esc", "esc", "esc")
	tm.WaitFor("Enter apply")
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}

func TestQAStudioEditorNameRulesAndANewThemesFileFollowsItsName(t *testing.T) {
	t.Parallel()
	tm := qaStudioEditEmber(t, harness.Launch{})
	tm.Press("ctrl+pgup")
	tm.WaitFor("Background tint")
	tm.Press("enter")
	tm.WaitFor("Theme Name")
	tm.Press("ctrl+a")
	tm.Type("rainbow dark")
	tm.Press("enter")
	tm.WaitFor("Another theme is already called Rainbow Dark")
	tm.Press("ctrl+a")
	tm.Type("Cinder")
	tm.Press("enter")
	tm.WaitFor("Preview: Cinder")
	waitLeft(tm, "ember.toml")
	tm.Press("ctrl+s")
	waitFile(tm, themeFile(tm, "ember"), `name = "Cinder"`)
	tm.Press("esc")
	tm.WaitFor("Enter apply")

	tm.Press("d")
	tm.WaitFor("Name the copy.")
	tm.Press("enter")
	tm.WaitFor("Preview: Cinder Copy")
	tm.Press("ctrl+pgup")
	waitLeft(tm, "cinder-copy.toml")
	tm.Press("enter")
	tm.WaitFor("Theme Name")
	tm.Press("ctrl+a")
	tm.Type("Midnight")
	tm.Press("enter")
	tm.WaitFor("A theme with the id midnight already exists")
	tm.Press("ctrl+a")
	tm.Type("Ash & Soot")
	tm.Press("enter")
	waitLeft(tm, "ash-soot.toml")
	tm.Press("ctrl+s")
	waitFile(tm, themeFile(tm, "ash-soot"), `name = "Ash & Soot"`)
	if !qaStudioGone(themeFile(tm, "cinder-copy")) {
		t.Fatal("renaming an unsaved theme still wrote a file under its first name")
	}
	tm.Press("esc")
	tm.WaitFor("Enter apply")
	tm.Press("esc")
	tm.WaitGone("Theme Studio")
	harness.Quit(t, tm)
}
