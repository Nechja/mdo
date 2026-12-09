package studio

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

const qaSweepTestPluginBinary = "./e2e/cmd/mdo-testplugin"

var qaSweepLines = []string{
	"---",
	"title: Gallery",
	"tags: [demo, sweep]",
	"---",
	"",
	"# Heading one",
	"",
	"## Heading two",
	"",
	"### Heading three",
	"",
	"#### Heading four",
	"",
	"##### Heading five",
	"",
	"###### Heading six",
	"",
	"Plain text with **bold**, *italic*, ***both***, ~~struck~~, ==marked== and `inline code`.",
	"A speling mistake and and a grammar issue. See [[Roadmap]], [[Missing Note]], ![[embed]] and [a link](https://example.com) #tag [^1].",
	"",
	"> A quote",
	"> [!note] Callout",
	"",
	"- bullet one",
	"  - nested",
	"1. ordered",
	"- [ ] todo",
	"- [x] done",
	"",
	"| Item | Qty | Total |",
	"|:-----|----:|------:|",
	"| Pens | 3 | =B2*2 |",
	"| Ink | 4 | =SUM(B2:B3) |",
	"",
	"```go",
	"func main() { // comment",
	"\tx := \"str\" + 42",
	"}",
	"```",
	"",
	"$E=mc^2$ and \\* escape <span>html</span>",
	"",
	"```pixels",
	"size: 6x4",
	"palette:",
	"  .: transparent",
	"  a: #5BCEFA",
	"  b: #F5A9B8",
	"  c: #FFFFFF",
	"---",
	"aabbcc",
	"aabbcc",
	"ccbbaa",
	"......",
	"```",
	"",
	"[^1]: A footnote.",
}

var qaSweepPixelColours = []theme.Color{theme.MustHex("#5BCEFA"), theme.MustHex("#F5A9B8"), theme.MustHex("#FFFFFF")}

func qaSweepLineOf(prefix string) string {
	for i, line := range qaSweepLines {
		if strings.HasPrefix(line, prefix) {
			return strconv.Itoa(i + 1)
		}
	}
	panic("no line starts with " + prefix)
}

func qaSweepGoTo(tm *rig.Term, prefix string) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(qaSweepLineOf(prefix))
	tm.Press("enter")
	tm.WaitGone("Go to Line")
}

type qaSweepRun struct {
	t       testing.TB
	tm      *rig.Term
	audit   *qaSweepAudit
	th      *theme.Theme
	colour  bool
	depth   draw.Depth
	inspect func(surface string, s *rig.Screen)
}

func (r *qaSweepRun) shot(name string, skip func(x, y int) bool) *rig.Screen {
	s := r.tm.Screen()
	r.tm.SnapshotPNG(name)
	switch {
	case r.inspect != nil:
		r.inspect(name, s)
	case r.colour:
		r.audit.scan(name, s, skip)
	case r.depth != draw.DepthTrue:
		r.audit.scanIndexed(name, s, r.depth, skip)
	}
	return s
}

func (r *qaSweepRun) role(role theme.Role) theme.Style { return r.th.Style(role) }

func qaSweepStyleDiffers(a, b rig.Cell) bool {
	return a.Fg != b.Fg || a.Bg != b.Bg || a.Bold != b.Bold || a.Reverse != b.Reverse || a.Underline != b.Underline || a.Italic != b.Italic || a.Faint != b.Faint
}

func (r *qaSweepRun) differ(surface, what string, s *rig.Screen, x1, y1, x2, y2 int, want float64) {
	r.differCells(surface, what, s.Cell(x1, y1), s.Cell(x2, y2), want)
}

func (r *qaSweepRun) differCells(surface, what string, a, b rig.Cell, want float64) {
	if !r.colour {
		if !qaSweepStyleDiffers(a, b) {
			r.audit.fail(surface, "state", what+": identical style without colour")
		}
		return
	}
	if qaSweepDistance(qaSweepForeground(a), qaSweepForeground(b)) >= want {
		return
	}
	r.audit.distinct(surface, what, qaSweepBackground(a), qaSweepBackground(b), want)
}

func (r *qaSweepRun) differBG(surface, what string, s *rig.Screen, x1, y1, x2, y2 int, want float64) {
	a, b := s.Cell(x1, y1), s.Cell(x2, y2)
	if !r.colour {
		if !qaSweepStyleDiffers(a, b) {
			r.audit.fail(surface, "state", what+": identical style without colour")
		}
		return
	}
	r.audit.distinct(surface, what, qaSweepBackground(a), qaSweepBackground(b), want)
}

func (r *qaSweepRun) tour() {
	t, tm := r.t, r.tm
	cols, rows := tm.Screen().Size()
	tm.WaitFor("Spelling: 2")
	tm.WaitFor("# Heading one")
	s := r.shot("write", nil)
	if r.colour {
		r.differ("write", "current line vs next line", s, cols-12, 2, cols-12, 4, qaSweepSubtleDistance)
	} else {
		nx, ny := find(t, s, " 1 ---")
		if !qaSweepStyleDiffers(s.Cell(nx+1, ny), s.Cell(nx+1, ny+1)) {
			r.audit.fail("write", "state", "the current line number looks like every other line number")
		}
	}
	sx, sy := find(t, s, "speling")
	if cell := s.Cell(sx, sy); !cell.Underlined() {
		r.audit.fail("write", "state", "misspelling is not underlined")
	}

	tm.Press("f6")
	s = tm.WaitFor("Grammar: 1 issue")
	gx, gy := find(t, s, "and and")
	if cell := s.Cell(gx, gy); !cell.Underlined() {
		r.audit.fail("write", "state", "grammar issue is not underlined")
	}
	qaSweepGoTo(tm, "A speling")
	tm.Press("ctrl+right", "ctrl+right")
	tm.Press("alt+j")
	tm.WaitFor("Add to Dictionary")
	s = r.shot("quickfix", nil)
	fx, fy := find(t, s, "spelling  ")
	ax, ay := find(t, s, "Add to Dictionary")
	r.differ("quickfix", "selected fix vs other item", s, fx, fy, ax, ay, qaSweepStateDistance)
	tm.Press("esc")
	tm.WaitGone("Add to Dictionary")

	tm.Press("home", "shift+down")
	tm.WaitFor("selected")
	s = r.shot("selection", nil)
	tx, ty := find(t, s, "A speling")
	bx, by := find(t, s, "Plain text")
	r.differ("selection", "selected text vs plain text", s, tx, ty, bx, by, qaSweepStateDistance)
	tm.Press("left")
	tm.WaitGone("selected")

	tm.Press("ctrl+f")
	tm.Type("Heading")
	tm.WaitFor("of 6")
	s = r.shot("find", nil)
	var hits []rig.Pos
	for _, p := range s.FindAll("Heading") {
		if p.X > 30 && p.Y > 3 && strings.Contains(s.Line(p.Y), "#") {
			hits = append(hits, p)
		}
	}
	if len(hits) < 3 {
		t.Fatalf("expected highlighted matches in the editor, found %d:\n%s", len(hits), s.Text())
	}
	plain := hits[0]
	activeAt := -1
	look := func(i int) rig.Cell {
		c := s.Cell(hits[i%len(hits)].X, hits[i%len(hits)].Y)
		return rig.Cell{Bg: c.Bg, Reverse: c.Reverse, Bold: !r.colour && c.Bold}
	}
	for i := range hits {
		if look(i) != look(i+1) && look(i) != look(i+2) {
			activeAt = i
		}
	}
	if activeAt < 0 {
		r.audit.fail("find", "state", "the active match looks like every other match")
	} else {
		plain = hits[(activeAt+1)%len(hits)]
		r.differBG("find", "active match vs other match", s, hits[activeAt].X, hits[activeAt].Y, plain.X, plain.Y, qaSweepStateDistance)
	}
	r.differBG("find", "match vs unmatched text", s, plain.X, plain.Y, plain.X+8, plain.Y, qaSweepStateDistance)
	tm.Press("esc")
	tm.WaitGone("of 6")

	tm.Press("ctrl+t")
	tm.WaitFor("Search inside every note")
	tm.Type("road")
	tm.WaitFor("# Roadmap")
	s = r.shot("finder", nil)
	rx, ry := find(t, s, " Roadmap  ")
	ox, oy := find(t, s, " Gallery  ")
	r.differBG("finder", "selected result vs other result", s, rx+1, ry+1, ox+1, oy+1, qaSweepStateDistance)
	tm.Press("esc")
	tm.WaitGone("Find Anything")

	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("theme")
	tm.WaitForFunc("the palette to rank the theme commands", func(s *rig.Screen) bool {
		_, y, ok := s.Find("Type a command")
		_, first, found := s.Find("View: Next Theme")
		return !ok && found && y == 0 && strings.Contains(s.Line(first-2), "theme")
	})
	s = r.shot("palette", nil)
	nx0, ny0 := find(t, s, "Next Theme")
	nx1, ny1 := find(t, s, "New Theme")
	r.differ("palette", "selected command vs other command", s, nx0, ny0, nx1, ny1, qaSweepStateDistance)
	tm.Press("esc")
	tm.WaitGone("Command Palette")

	tm.Press("f10", "right")
	tm.WaitFor("Redo")
	s = r.shot("menu", nil)
	ux, uy := find(t, s, "Redo")
	cx, cy := find(t, s, "Paste")
	sx, sy = find(t, s, "Cut")
	r.differBG("menu", "selected item vs other item", s, sx, sy, cx, cy, qaSweepStateDistance)
	enabled, disabled := s.Cell(cx, cy), s.Cell(ux, uy)
	if r.colour {
		r.audit.distinct("menu", "disabled item text vs enabled item text", qaSweepForeground(disabled), qaSweepForeground(enabled), qaSweepStateDistance)
		if ratio := theme.Contrast(qaSweepThemeColor(qaSweepForeground(disabled)), qaSweepThemeColor(qaSweepBackground(disabled))); ratio < qaSweepDimContrast {
			r.audit.report("menu", "disabled<3.0", s, ux, uy, qaSweepForeground(disabled), qaSweepBackground(disabled), ratio)
		}
	} else if !qaSweepStyleDiffers(enabled, disabled) {
		r.audit.fail("menu", "state", "disabled item looks like an enabled one without colour")
	}
	tm.Press("esc")
	tm.WaitGone("Redo")
	tm.Press("f10", "down", "down", "down", "right")
	tm.WaitFor("Open Recent")
	tm.WaitForFunc("the recent files submenu", func(s *rig.Screen) bool {
		_, row, ok := s.Find("Open Recent")
		for _, p := range s.FindAll("Gallery.md") {
			if ok && p.Y == row {
				return true
			}
		}
		return false
	})
	r.shot("submenu", nil)
	tm.Press("esc", "esc")
	tm.WaitGone("Open Recent")

	before := tm.Screen()
	ox, oy = find(t, before, "Outline")
	tm.Click(ox, oy)
	tm.WaitFor("Filter headings")
	tm.Press("alt+p")
	tm.WaitFor("Not in the dictionary")
	tm.Press("alt+b")
	tm.WaitFor("LINKED MENTIONS")
	tm.WaitGone("Searching your notes")
	s = r.shot("panels", nil)
	_, pyy := find(t, s, "Problems")
	bx, byy := find(t, s, "Backlinks")
	focusedTitle := s.Cell(bx, byy)
	tm.Press("esc")
	tm.WaitForFunc("focus to return to the editor", func(s *rig.Screen) bool { return s.CursorVisible && s.Cursor.Y < pyy })
	if unfocused := tm.Screen().Cell(bx, byy); !qaSweepStyleDiffers(focusedTitle, unfocused) {
		r.audit.fail("panels", "state", "focused and unfocused Backlinks panel look the same")
	}
	tm.Press("alt+p")
	tm.WaitGone("Not in the dictionary")
	tm.Press("alt+b")
	tm.WaitGone("LINKED MENTIONS")

	tm.Press("ctrl+home")
	tm.Type("x")
	tm.Press("ctrl+w")
	tm.WaitFor("Don't Save")
	s = r.shot("confirm", nil)
	vx, vy := find(t, s, "Save  ")
	dx, dy := find(t, s, "Don't Save")
	nx, ny := find(t, s, "Cancel")
	r.differ("confirm", "focused button vs plain button", s, vx, vy, nx, ny, qaSweepStateDistance)
	r.differ("confirm", "danger button vs plain button", s, dx, dy, nx, ny, qaSweepStateDistance)
	r.differ("confirm", "danger button vs focused button", s, dx, dy, vx, vy, qaSweepStateDistance)
	tm.Press("esc")
	tm.WaitGone("Don't Save")
	tm.Press("backspace")

	qaSweepGoTo(tm, "| Pens")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right", "right", "down")
	tm.WaitFor("Cell C3")
	tm.Press("f2")
	tm.WaitFor("=SUM(B2:B3)")
	s = r.shot("grid", nil)
	tm.Press("esc")
	tm.Press("ctrl+e")
	tm.WaitFor("| Pens")

	qaSweepGoTo(tm, "```pixels")
	tm.Press("alt+u")
	tm.WaitFor("4 px")
	r.audit.allow(append([]theme.Color{theme.RGB(0, 0, 0)}, qaSweepPixelColours...)...)
	r.shot("pixels", func(x, y int) bool { return x >= cols/3 && y >= 4 && y < rows-4 })
	tm.Press("ctrl+e")
	tm.WaitFor("```pixels")
	r.audit.allow()

	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("Talk")
	tm.WaitFor("Talk.md")
	tm.Press("enter")
	tm.WaitFor("# Launch day")
	tm.Press("f5")
	tm.WaitFor("1 / 2")
	r.shot("deck", nil)
	tm.Press("esc")
	tm.WaitFor("# Launch day")

	tm.Press("shift+f9")
	tm.WaitFor("Colour theme")
	r.shot("preferences", nil)
	tm.Press("esc")
	tm.WaitGone("Colour theme")

	runFromPalette(tm, "Theme: Open Studio…")
	tm.WaitFor("Preview: ")
	swatches := []theme.Color{theme.RGB(0, 0, 0), theme.RGB(255, 255, 255)}
	for _, other := range theme.Builtins() {
		swatches = append(swatches, other.Stripes()...)
	}
	r.audit.allow(swatches...)
	r.shot("studio", func(x, y int) bool { return x < cols/2 && tm.Screen().Cell(x, y).Content == " " })
	r.audit.allow()
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	_ = rows
}

func (r *qaSweepRun) toasts(tm *rig.Term) {
	r.tm = tm
	tm.WaitFor("# Heading one")
	runFromPalette(tm, "Test: Show Every Toast Level")
	tm.WaitFor("Error toast")
	alarms := r.shot("toasts", nil)
	tm.ClickText("Error toast")
	tm.WaitGone("Error toast")
	tm.ClickText("Warning toast")
	tm.WaitGone("Warning toast")
	runFromPalette(tm, "Test: Show the Calm Toast Levels")
	tm.WaitFor("Success toast")
	calm := r.shot("calm-toasts", nil)
	type label struct {
		text  string
		label rig.Cell
		icon  rig.Cell
	}
	var labels []label
	for _, shot := range []struct {
		s     *rig.Screen
		texts []string
	}{{calm, []string{"Info toast", "Success toast"}}, {alarms, []string{"Warning toast", "Error toast"}}} {
		for _, text := range shot.texts {
			x, y := find(r.t, shot.s, text)
			labels = append(labels, label{text, shot.s.Cell(x, y), shot.s.Cell(x-2, y)})
		}
	}
	for i, a := range labels {
		for _, b := range labels[i+1:] {
			if r.colour {
				r.differCells("toasts", a.text+" vs "+b.text, a.label, b.label, qaSweepStateDistance)
			} else if a.icon.Content == b.icon.Content {
				r.audit.fail("toasts", "state", a.text+" and "+b.text+" carry the same icon without colour")
			}
		}
	}
}

const qaSweepTalk = "# Launch day\n\nOpening words with **bold**, *italic*, `code` and a [link](https://example.com).\n\n- one\n- two\n\n> A quote\n\n```go\nfunc main() {}\n```\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n---\n\n# Numbers\n\n1. first\n2. second\n"

func qaSweepConfig(id string) string {
	return "theme = \"" + id + "\"\n[ui]\n[grammar]\nenabled = true\nprovider = \"rules\"\n[autosave]\nmode = \"off\"\n"
}

func qaSweepStart(t testing.TB, id, binary string, env ...string) *rig.Term {
	dir := vaultWith(t, map[string]string{"Gallery.md": strings.Join(qaSweepLines, "\n") + "\n", "Talk.md": qaSweepTalk})
	return harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Args: []string{".", "Gallery.md"}, Config: qaSweepConfig(id), Env: env})
}

func qaSweepThemeIDs() []string {
	if only := os.Getenv("QA_SWEEP_THEMES"); only != "" {
		return strings.Split(only, ",")
	}
	var ids []string
	for _, th := range theme.Builtins() {
		ids = append(ids, th.ID)
	}
	return ids
}

func TestQASweepEveryThemeIsLegibleOnEverySurface(t *testing.T) {
	t.Parallel()
	ids := qaSweepThemeIDs()
	if len(ids) != 55 && os.Getenv("QA_SWEEP_THEMES") == "" {
		t.Fatalf("expected 55 built-in themes, found %d", len(ids))
	}
	rig.Build(t, studioBinary)
	rig.Build(t, qaSweepTestPluginBinary)
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th := builtinTheme(id)
			run := &qaSweepRun{t: t, th: th, audit: qaSweepNewAudit(th), colour: true}
			run.tm = qaSweepStart(t, id, studioBinary, "COLORTERM=truecolor")
			run.tour()
			run.toasts(qaSweepStart(t, id, qaSweepTestPluginBinary, "COLORTERM=truecolor"))
			low := run.audit.lowest
			t.Logf("%s: %d text cells audited, tightest pair %s on %s = %.2f (needs %.1f) at %s %d,%d %q", id, run.audit.cells, low.fg, low.bg, low.ratio, low.want, low.surface, low.x, low.y, low.text)
			if table := run.audit.table(); table != "" {
				t.Errorf("appearance defects (theme, surface, kind, x,y, text, fg, bg, ratio, cells):\n%s", table)
			}
		})
	}
}

var qaSweepProfiles = []struct {
	name  string
	env   []string
	depth draw.Depth
}{
	{"no-color", []string{"NO_COLOR=1"}, draw.DepthTrue},
	{"256-colours", []string{"COLORTERM=", "TERM=xterm-256color"}, draw.Depth256},
	{"16-colours", []string{"COLORTERM=", "TERM=xterm"}, draw.Depth16},
}

func TestQASweepStatesSurviveWithoutTruecolour(t *testing.T) {
	t.Parallel()
	rig.Build(t, studioBinary)
	rig.Build(t, qaSweepTestPluginBinary)
	for _, profile := range qaSweepProfiles {
		for _, id := range qaSweepThemeIDs() {
			t.Run(profile.name+"/"+id, func(t *testing.T) {
				t.Parallel()
				th := builtinTheme(id)
				run := &qaSweepRun{t: t, th: th, audit: qaSweepNewAudit(th), depth: profile.depth}
				run.tm = qaSweepStart(t, id, studioBinary, profile.env...)
				cols, rows := run.tm.Screen().Size()
				run.tour()
				run.toasts(qaSweepStart(t, id, qaSweepTestPluginBinary, profile.env...))
				for surface, cells := range run.audit.shadowed {
					t.Logf("%s: %d low-contrast cells exempt as dialog shadow", surface, cells)
					if limit := 2 * (cols + 2*rows); cells > limit {
						t.Errorf("%s: %d cells exempt as dialog shadow, more than two dialogs' shadows (%d) can cover", surface, cells, limit)
					}
				}
				run.audit.forgive(t, profile.name)
				if table := run.audit.table(); table != "" {
					t.Errorf("appearance defects with %s (theme, surface, kind, x,y, text, fg, bg, ratio, cells):\n%s", profile.name, table)
				}
			})
		}
	}
}

func qaSweepPrivateUse(content string) bool {
	for _, r := range content {
		if (r >= 0xe000 && r <= 0xf8ff) || r >= 0xf0000 {
			return true
		}
	}
	return false
}

func TestQASweepIconSetsStayInTheirLane(t *testing.T) {
	t.Parallel()
	rig.Build(t, studioBinary)
	rig.Build(t, qaSweepTestPluginBinary)
	document := strings.Join(qaSweepLines, "") + qaSweepTalk
	checks := map[string]func(t *testing.T, surface string, s *rig.Screen){
		"ascii": func(t *testing.T, surface string, s *rig.Screen) {
			cols, rows := s.Size()
			for y := 0; y < rows; y++ {
				for x := 0; x < cols; x++ {
					for _, r := range s.Cell(x, y).Content {
						if r > 126 && !strings.ContainsRune(document, r) && !(surface == "pixels" && r >= 0x2580 && r <= 0x259f) {
							t.Errorf("%s: non-ASCII %q (%U) at %d,%d near %q", surface, r, r, x, y, qaSweepContext(s, x, y))
						}
					}
				}
			}
		},
		"nerd": func(t *testing.T, surface string, s *rig.Screen) {
			cols, rows := s.Size()
			for y := 0; y < rows; y++ {
				for x := 0; x < cols-1; x++ {
					cell, next := s.Cell(x, y), s.Cell(x+1, y)
					if qaSweepPrivateUse(cell.Content) && strings.TrimSpace(next.Content) != "" {
						t.Errorf("%s: nerd glyph %U at %d,%d is not followed by a blank cell (%q), wide-rendering fonts would overlap", surface, []rune(cell.Content)[0], x, y, qaSweepContext(s, x, y))
					}
				}
			}
		},
	}
	for set, check := range checks {
		t.Run(set, func(t *testing.T) {
			t.Parallel()
			th := builtinTheme(theme.DefaultID)
			seen := 0
			run := &qaSweepRun{t: t, th: th, audit: qaSweepNewAudit(th), inspect: func(surface string, s *rig.Screen) {
				seen++
				check(t, surface, s)
			}}
			run.tm = qaSweepStart(t, theme.DefaultID, studioBinary, "MDO_ICONS="+set)
			run.tour()
			run.toasts(qaSweepStart(t, theme.DefaultID, qaSweepTestPluginBinary, "MDO_ICONS="+set))
			if seen < 15 {
				t.Errorf("only %d surfaces were inspected", seen)
			}
		})
	}
}
