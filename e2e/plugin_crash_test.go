package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const (
	faultKey  = "ctrl+f12"
	suiteNote = "# Suite\n\nBack to [[Roadmap]] with teh typo and an good day.\n\n" +
		"| Item | Count |\n|------|------:|\n| Pens |    12 |\n\n---\n\n## Second slide\n\n" +
		"```pixels\nsize: 3x3\npalette:\n  .: transparent\n  r: #E40303 red\n---\nr.r\nrrr\n.r.\n```\n\nThe end.\n"
)

var wordCount = regexp.MustCompile(`(\d+) words`)

func countedWords(s *rig.Screen) int {
	_, rows := s.Size()
	if m := wordCount.FindStringSubmatch(s.Line(rows - 1)); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return -1
}

func suiteGoto(tm *rig.Term, line int) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(strconv.Itoa(line))
	tm.Press("enter")
	tm.WaitFor(fmt.Sprintf("Ln %d, Col 1", line))
}

func suitePalette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

type crashCase struct {
	id      string
	name    string
	command string
	open    func(tm *rig.Term) (owned string)
	provoke func(tm *rig.Term)
	after   func(t *testing.T, tm *rig.Term)
}

func dottedUnder(text string, want bool) func(s *rig.Screen) bool {
	return func(s *rig.Screen) bool {
		x, y, ok := s.Find(text)
		return ok && (s.Cell(x, y).Underline == rig.UnderlineDotted) == want
	}
}

func curlyUnder(text string, want bool) func(s *rig.Screen) bool {
	return func(s *rig.Screen) bool {
		x, y, ok := s.Find(text)
		return ok && (s.Cell(x, y).Underline == rig.UnderlineCurly) == want
	}
}

func nextProblemStillWorks(t *testing.T, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+home", "f7")
	tm.WaitFor("Problem 1 of 1")
	tm.Press("alt+p")
	tm.WaitFor("All 1")
	tm.Press("alt+p")
	tm.WaitGone("All 1")
}

var crashCases = []crashCase{
	{id: "wordcount", name: "Word Count", command: "Document Statistics",
		open: func(tm *rig.Term) string { return " words" }},
	{id: "find", name: "Find & Replace", command: "Find Next",
		open: func(tm *rig.Term) string {
			tm.Press("ctrl+f")
			tm.Type("Pens")
			tm.WaitFor("1 of 1")
			return "1 of 1"
		}},
	{id: "mdedit", name: "Markdown Editing", command: "Toggle Task Checkbox",
		open:    func(tm *rig.Term) string { return "" },
		provoke: func(tm *rig.Term) { tm.Press("right") },
		after: func(t *testing.T, tm *rig.Term) {
			tm.Press("alt+o")
			tm.WaitFor(menuCorner)
			tm.WaitFor("Slides  ")
			tm.ExpectNoText("Strikethrough")
			tm.Press("esc")
			tm.WaitGone(menuCorner)
		}},
	{id: "outline", name: "Outline", command: "Go to Heading",
		open: func(tm *rig.Term) string {
			suitePalette(tm, "Focus Outline")
			tm.WaitFor("Filter headings")
			return "Filter headings"
		}},
	{id: "links", name: "Links", command: "Show Local Graph",
		open: func(tm *rig.Term) string {
			tm.Press("alt+b")
			tm.WaitFor("LINKED MENTIONS")
			return "LINKED MENTIONS"
		}},
	{id: "spell", name: "Spelling", command: "Manage Dictionary",
		open: func(tm *rig.Term) string {
			tm.WaitForFunc("the typo to be underlined", curlyUnder("teh", true))
			suitePalette(tm, "Check Spelling…")
			tm.WaitFor("Not in dictionary")
			return "Not in dictionary"
		},
		after: func(t *testing.T, tm *rig.Term) {
			tm.WaitForFunc("the spelling underline to go", curlyUnder("teh", false))
			tm.WaitForFunc("the grammar underline to stay", dottedUnder("an good", true))
			nextProblemStillWorks(t, tm)
		}},
	{id: "grammar", name: "Grammar", command: "Check Grammar on Save",
		open: func(tm *rig.Term) string {
			tm.WaitForFunc("the grammar issue to be underlined", dottedUnder("an good", true))
			suitePalette(tm, "Grammar: Set Up AI…")
			tm.WaitFor("Where should grammar checks run?")
			return "Where should grammar checks run?"
		},
		after: func(t *testing.T, tm *rig.Term) {
			tm.WaitForFunc("the grammar underline to go", dottedUnder("an good", false))
			tm.WaitForFunc("the spelling underline to stay", curlyUnder("teh", true))
			tm.WaitGone("Grammar: basic")
			nextProblemStillWorks(t, tm)
		}},
	{id: "mathlines", name: "Mathlines", command: "New Spreadsheet",
		open: func(tm *rig.Term) string {
			suiteGoto(tm, 7)
			tm.Press("alt+a")
			tm.WaitFor("fx Pens")
			return "fx Pens"
		},
		after: func(t *testing.T, tm *rig.Term) { tm.WaitFor("| Pens |    12 |") }},
	{id: "deck", name: "Deck", command: "Present from First Slide",
		open: func(tm *rig.Term) string {
			tm.Press("f5")
			tm.WaitFor("1 / 2")
			return "1 / 2"
		},
		after: func(t *testing.T, tm *rig.Term) { tm.WaitFor("| Pens |    12 |") }},
	{id: "pixels", name: "Pixels", command: "Insert Drawing",
		open: func(tm *rig.Term) string {
			suiteGoto(tm, 20)
			tm.Press("alt+u")
			tm.WaitFor("Zoom ")
			return "Zoom "
		},
		after: func(t *testing.T, tm *rig.Term) { tm.WaitFor("```pixels") }},
	{id: "themestudio", name: "Theme Studio", command: "Random Pride Theme",
		open: func(tm *rig.Term) string {
			suitePalette(tm, "Theme: Open Studio")
			tm.WaitFor("Preview: ")
			return "Preview: "
		}},
	{id: "settingsui", name: "Preferences", command: "Preferences",
		open: func(tm *rig.Term) string {
			tm.Press("shift+f9")
			tm.WaitFor("Search settings, shortcuts and plugins")
			return "Search settings, shortcuts and plugins"
		}},
	{id: "export", name: "Export", command: "Export as Plain Text",
		open: func(tm *rig.Term) string {
			suitePalette(tm, "Export…")
			tm.WaitFor("HTML, print-friendly light")
			return "HTML, print-friendly light"
		}},
}

func TestEveryRealPluginCrashIsIsolated(t *testing.T) {
	t.Parallel()
	for _, c := range crashCases {
		t.Run(c.id, func(t *testing.T) {
			t.Parallel()
			dir := sampleVault(t)
			path := filepath.Join(dir, "Suite.md")
			writeFile(t, path, suiteNote)
			tm := start(t, launch{
				dir: dir, args: []string{"Suite.md"}, config: "[grammar]\nenabled = true\nprovider = \"rules\"\n",
				env: []string{"MDO_DEBUG_PANIC_PLUGIN=" + c.id},
			})
			tm.WaitFor("# Suite")
			tm.WaitFor("Ln 1, Col 1")
			tm.WaitFor("Spelling: 1")
			owned := c.open(tm)
			tm.Press(faultKey)
			if c.provoke != nil {
				c.provoke(tm)
			}
			tm.WaitFor("Plugin " + c.name + " crashed")
			if owned != "" {
				tm.WaitGone(owned)
			}
			if c.after != nil {
				c.after(t, tm)
			}

			tm.Press("ctrl+end")
			before := countedWords(tm.Screen())
			tm.Type("still editing")
			tm.WaitFor("still editing")
			if c.id != "wordcount" {
				tm.WaitForFunc("the word count to follow the typing", func(s *rig.Screen) bool { return countedWords(s) == before+2 })
			}
			tm.Press("ctrl+s")
			tm.WaitFor("Saved Suite.md")
			if got, want := readFile(t, path), suiteNote+"still editing\n"; got != want {
				t.Fatalf("saved bytes after the crash:\n%q\nwant\n%q", got, want)
			}

			if s := paletteQuery(tm, c.command); !s.Contains("No matching commands") {
				t.Fatalf("the palette still offers %q of the crashed plugin:\n%s", c.command, s.Text())
			}
			tm.Press("esc")
			tm.WaitGone("─ Command Palette ─")
			tm.Press("f10")
			tm.WaitFor(menuCorner)
			tm.Press("esc")
			tm.WaitGone(menuCorner)

			tm.WaitForFunc("the injected fault in the log", func(*rig.Screen) bool {
				data, err := os.ReadFile(filepath.Join(tm.ConfigDir(), "mdo.log"))
				return err == nil && strings.Contains(string(data), "plugin "+c.id+" panicked: injected fault")
			})
			if log := readFile(t, filepath.Join(tm.ConfigDir(), "mdo.log")); strings.Count(log, " panicked: ") != 1 {
				t.Fatalf("more than the injected plugin panicked:\n%s", log)
			}
			quit(t, tm)
		})
	}
}
