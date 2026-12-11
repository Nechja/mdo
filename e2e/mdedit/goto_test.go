package mdedit_test

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func longDoc() string {
	var sb strings.Builder
	titles := map[int]string{1: "# Top", 41: "## Middle part", 81: "### Deep dive", 161: "## Far end"}
	for i := 1; i <= 200; i++ {
		if title, ok := titles[i]; ok {
			sb.WriteString(title + "\n")
			continue
		}
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	return sb.String()
}

func (e *editor) openGoToHeading(act func()) {
	e.t.Helper()
	act()
	e.WaitFor("Type to filter headings")
}

func TestGoToHeadingPreviewsWhileBrowsingAndEscRestoresThePosition(t *testing.T) {
	t.Parallel()
	e := open(t, longDoc(), harness.Launch{})
	e.goTo(5, 4)
	e.openGoToHeading(func() { e.Press("alt+m") })
	scr := e.WaitFor("Ln 161")
	for _, item := range []string{"Top  H1", "  Middle part  H2", "    Deep dive  H3", "  Far end  H2", "Ln 1", "Ln 41", "Ln 81"} {
		if !scr.Contains(item) {
			t.Errorf("the picker does not list %q", item)
		}
	}
	e.ExpectNoText("160 line 160")
	e.Press("down", "down", "down")
	e.WaitFor("160 line 160")
	e.WaitFor("Ln 161, Col 1")
	e.Press("up")
	e.WaitFor("  82 line 82")
	e.Press("esc")
	e.WaitGone("Type to filter headings")
	e.at(5, 4)
	e.WaitFor("   6 line 6")
	e.Type("X")
	e.WaitFor("linXe 5")
	e.ExpectTitle("● doc.md — " + e.Folder() + " — MDO")
	e.discard()
}

func TestGoToHeadingFiltersAndJumpsFromKeyMenuPaletteAndMouse(t *testing.T) {
	t.Parallel()
	e := open(t, longDoc(), harness.Launch{})
	e.openGoToHeading(func() { e.Press("alt+m") })
	e.Type("far")
	e.WaitGone("Middle part")
	e.WaitFor("160 line 160")
	e.Press("enter")
	e.WaitGone("Type to filter headings")
	e.at(161, 1)
	e.Type("Z")
	e.WaitFor("Z## Far end")
	e.Press("ctrl+z")
	e.openGoToHeading(func() { e.menu("Go", "Go to Heading…") })
	at := e.Screen().FindAll("Deep dive  H3")[0]
	e.Click(at.X+2, at.Y)
	e.at(81, 1)
	e.WaitFor("Type to filter headings")
	at = e.Screen().FindAll("Far end  H2")[0]
	e.DoubleClick(at.X+2, at.Y)
	e.WaitGone("Type to filter headings")
	e.at(161, 1)
	e.openGoToHeading(func() { e.palette("Go to Heading…") })
	e.Type("zzzz")
	e.WaitFor("No headings match")
	e.Press("enter", "esc")
	e.WaitGone("Type to filter headings")
	e.at(161, 1)
	e.openGoToHeading(func() { e.palette("Go to Heading…") })
	e.Type("top")
	e.Press("enter")
	e.at(1, 1)
	e.discard()
}

func TestGoToHeadingOnCtrlShiftOInKittyTerminals(t *testing.T) {
	t.Parallel()
	e := open(t, longDoc(), harness.Launch{Keyboard: rig.KeyboardKitty})
	e.openGoToHeading(func() { e.Press("ctrl+shift+o") })
	e.Type("middle")
	e.Press("enter")
	e.at(41, 1)
	e.discard()
}

func TestGoToHeadingExplainsADocumentWithoutHeadings(t *testing.T) {
	t.Parallel()
	e := open(t, "nothing here\n", harness.Launch{})
	e.Press("alt+m")
	e.WaitFor("This document has no headings yet")
	e.ExpectNoText("Type to filter headings")
	e.Type("ok ")
	e.expectRow(0, "ok nothing here")
	e.discard()
}

func TestOutlineKeepsTheCurrentHeadingInViewInALongList(t *testing.T) {
	t.Parallel()
	var sb strings.Builder
	for i := 1; i <= 120; i++ {
		fmt.Fprintf(&sb, "## Section %d\n\ntext\n\n", i)
	}
	e := open(t, sb.String(), harness.Launch{})
	e.showOutline()
	e.Press("esc")
	e.WaitFor("Section 1")
	e.ExpectNoText("   Section 120")
	e.Press("ctrl+end")
	scr := e.WaitFor("   Section 120")
	at := scr.FindAll("   Section 120")[0]
	e.ExpectCellBg(at.X+3, at.Y, e.bg(theme.CurrentLine))
	e.goTo(237, 1)
	scr = e.WaitFor("   Section 60")
	at = scr.FindAll("   Section 60")[0]
	e.ExpectCellBg(at.X+3, at.Y, e.bg(theme.CurrentLine))
	e.Wheel(5, outlineTop+3, -12)
	e.WaitGone("   Section 60")
	e.Wheel(5, outlineTop+3, 12)
	e.WaitFor("   Section 60")
	e.discard()
}

func TestOutlineFollowsTheActiveDocumentAcrossTabs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, dir+"/other.md", "# Other file\n\n## Its part\n")
	e := openIn(t, dir, "# Main file\n", harness.Launch{Args: []string{"other.md"}})
	e.showOutline()
	e.expectOutline("   Main file")
	e.ClickText("other.md")
	e.expectOutline(" ⌄ Other file", "     Its part")
	e.palette("Focus Outline")
	e.Type("be")
	e.WaitFor("No headings match")
	e.ClickText("doc.md")
	e.expectOutline("   Main file")
	e.discard()
}

func TestOutlineAndGoToHeadingInATinyTerminalWithAsciiIconsThroughAResize(t *testing.T) {
	t.Parallel()
	e := open(t, treeDoc, harness.Launch{Cols: 60, Rows: 16, Env: []string{"MDO_ICONS=ascii"}, Args: []string{"--theme", "rainbow-light"}})
	e.Resize(100, 30)
	e.palette("Focus Outline")
	e.WaitFor("? Filter headings")
	e.WaitFor("v Title")
	e.WaitFor("  v Alpha section")
	e.Type("skip")
	e.WaitFor("? skip")
	e.WaitGone("v Alpha section")
	e.Resize(60, 16)
	e.WaitGone("? skip")
	e.Resize(100, 30)
	e.WaitFor("? skip")
	e.WaitFor("Skipped level")
	e.Press("enter")
	e.at(13, 1)
	e.Resize(60, 16)
	e.WaitGone("? skip")
	e.Press("alt+m")
	e.WaitFor("Type to filter headings")
	e.WaitFor("Setext heading  H2")
	e.Resize(90, 24)
	e.WaitFor("Setext heading  H2")
	e.Resize(60, 16)
	e.WaitFor("Type to filter headings")
	e.Type("alpha")
	e.Press("enter")
	e.at(5, 1)
	e.discard()
}
