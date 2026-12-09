package pixels

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

const pixelsBinary = "./cmd/mdo"

const quiet = 60 * time.Millisecond

const artHeader = "# Art\n\nBefore the drawing.\n\n"

const artBlock = "```pixels\n" +
	"size: 8x6\n" +
	"palette:\n" +
	"  .: transparent\n" +
	"  r: #E40303 red\n" +
	"  g: #008026 green\n" +
	"  b: #004DFF blue\n" +
	"---\n" +
	"........\n" +
	".rr.....\n" +
	".rr.....\n" +
	"....gg..\n" +
	"....gg..\n" +
	"........\n" +
	"```\n"

const artFooter = "\nAfter the drawing.\n"

const artNote = artHeader + artBlock + artFooter

var (
	red   = rig.Hex("#E40303")
	green = rig.Hex("#008026")
	blue  = rig.Hex("#004DFF")
)

func start(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Cmd = pixelsBinary
	return harness.Start(t, l)
}

func vaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

func openArt(t testing.TB, content string, l harness.Launch) *rig.Term {
	t.Helper()
	l.Dir = vaultWith(t, map[string]string{"Art.md": content})
	l.Args = append([]string{"Art.md"}, l.Args...)
	tm := start(t, l)
	tm.WaitFor("```pixels")
	return tm
}

func openCanvas(t testing.TB, content string, l harness.Launch) *rig.Term {
	t.Helper()
	tm := openArt(t, content, l)
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	return tm
}

func artPath(tm *rig.Term) string { return filepath.Join(tm.Dir(), "Art.md") }

func rigColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func drawColor(c draw.Color) rig.Color { return rig.RGB(c.R, c.G, c.B) }

func pixelColor(c px.RGB) rig.Color { return rig.RGB(c.R, c.G, c.B) }

func builtinTheme(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func runFromPalette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func clickMenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	line := tm.Screen().Line(0)
	x := strings.Index(line, " "+title+" ")
	if x < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, line)
	}
	tm.Click(len([]rune(line[:x]))+2, 0)
}

func save(t testing.TB, tm *rig.Term) string {
	t.Helper()
	tm.WaitFor("Art.md ●")
	tm.Press("ctrl+s")
	tm.WaitFor("Art.md ×")
	return harness.ReadFile(t, artPath(tm))
}

type geometry struct {
	x0, y0 int
	zoom   int
	viewX  int
	viewY  int
}

func zoomOf(t testing.TB, s *rig.Screen) int {
	t.Helper()
	_, rows := s.Size()
	status := s.Line(rows - 1)
	at := strings.Index(status, "Zoom ")
	if at < 0 {
		t.Fatalf("no zoom in the status bar %q", status)
	}
	digits := strings.TrimLeft(status[at+len("Zoom "):], "×x")
	zoom := 0
	for _, r := range digits {
		if r < '0' || r > '9' {
			break
		}
		zoom = zoom*10 + int(r-'0')
	}
	if zoom == 0 {
		t.Fatalf("zoom is not settled in %q", status)
	}
	return zoom
}

func locate(t testing.TB, tm *rig.Term) geometry {
	t.Helper()
	s := tm.WaitForFunc("a settled zoom", func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), "Zoom ") && !strings.Contains(s.Line(rows-1), "Zoom ×0")
	})
	g := geometry{zoom: zoomOf(t, s)}
	bx, by := find(t, s, "Write ")
	g.viewX, g.viewY = bx-4, by
	cols, rows := s.Size()
	left := g.viewX + 20
	g.x0, g.y0 = -1, -1
	for x := left; x < cols; x++ {
		if s.Cell(x, g.viewY+2).Content == "0" && (x == left || s.Cell(x-1, g.viewY+2).Content == " ") {
			g.x0 = x
			break
		}
	}
	for y := g.viewY + 3; y < rows-1; y++ {
		if s.Cell(g.viewX+18, y).Content == "0" && s.Cell(g.viewX+17, y).Content == " " {
			g.y0 = y
			break
		}
	}
	if g.x0 < 0 || g.y0 < 0 {
		t.Fatalf("pixel 0,0 is not on the rulers:\n%s", s.Text())
	}
	return g
}

func (g geometry) cell(x, y int) (int, int) {
	return g.x0 + x*g.zoom + g.zoom/2, g.y0 + y*g.zoom/2 + (g.zoom/2-1)/2
}

func (g geometry) probe(x, y int) (int, int) {
	return g.x0 + x*g.zoom + 1, g.y0 + y*g.zoom/2 + g.zoom/2 - 1
}

func park(tm *rig.Term, g geometry) {
	tm.MouseMove(g.viewX+40, g.viewY)
}

func expectPixel(t testing.TB, tm *rig.Term, g geometry, x, y int, want rig.Color) {
	t.Helper()
	cx, cy := g.probe(x, y)
	tm.ExpectCellBg(cx, cy, want)
}

func dragPixels(tm *rig.Term, g geometry, button rig.MouseButton, x1, y1, x2, y2 int, mods ...rig.Mod) {
	ax, ay := g.cell(x1, y1)
	bx, by := g.cell(x2, y2)
	tm.DragButton(button, ax, ay, bx, by, mods...)
}

func clickPixel(tm *rig.Term, g geometry, x, y int) {
	cx, cy := g.cell(x, y)
	tm.Click(cx, cy)
}

func separated(from, ink, against draw.Color, ratio float64) draw.Color {
	for amount := 0.02; amount < 1; amount += 0.01 {
		mixed := from.Mix(ink, amount)
		if theme.Contrast(theme.RGB(mixed.R, mixed.G, mixed.B), theme.RGB(against.R, against.G, against.B)) >= ratio {
			return mixed
		}
	}
	return ink
}

func checker(th *theme.Theme) (light, dark rig.Color) {
	workspace := draw.FromThemeColor(th.Style(theme.AppBG).BG)
	ink := draw.FromThemeColor(th.On(theme.Text, theme.EditorBG).FG)
	near := separated(workspace, ink, workspace, 1.2)
	return drawColor(separated(near, ink, near, 1.28)), drawColor(near)
}

func isChecker(th *theme.Theme, c rig.Color) bool {
	light, dark := checker(th)
	return c.Near(light, 2) || c.Near(dark, 2)
}

func expectClear(t testing.TB, tm *rig.Term, g geometry, th *theme.Theme, x, y int) {
	t.Helper()
	cx, cy := g.probe(x, y)
	tm.WaitForFunc("a transparent pixel", func(s *rig.Screen) bool { return isChecker(th, s.Cell(cx, cy).Bg) })
}

func block(rows ...string) string {
	return "```pixels\nsize: 8x6\npalette:\n  .: transparent\n  r: #E40303 red\n  g: #008026 green\n  b: #004DFF blue\n---\n" +
		strings.Join(rows, "\n") + "\n```\n"
}

func expectFile(t testing.TB, tm *rig.Term, want string) {
	t.Helper()
	got := ""
	defer func() {
		if got != want {
			t.Logf("Art.md on disk:\n%s\nwant:\n%s", got, want)
		}
	}()
	tm.Press("ctrl+s")
	tm.WaitForFunc("Art.md on disk to match", func(s *rig.Screen) bool {
		if s.Contains("Art.md ●") {
			return false
		}
		data, err := os.ReadFile(artPath(tm))
		got = string(data)
		return err == nil && got == want
	})
}

func waitTool(tm *rig.Term, name string) {
	tm.WaitForFunc("the "+name+" tool", func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), " "+name+" ")
	})
}

func expectPixelNear(t testing.TB, tm *rig.Term, g geometry, x, y int, want rig.Color) {
	t.Helper()
	cx, cy := g.probe(x, y)
	tm.ExpectCellBg(cx, cy, want, 64)
}

func finish(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+s")
	harness.Quit(t, tm)
}

func unhover(tm *rig.Term, g geometry) {
	cx, cy := g.cell(0, 0)
	tm.MouseMove(cx, cy)
	tm.WaitFor("X 0, Y 0")
	park(tm, g)
	tm.WaitGone("X 0, Y 0")
}
