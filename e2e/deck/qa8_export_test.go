package deck

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/theme"
)

const qa8StyledDeck = "---\ndeck:\n  header: Team Sync\n  footer: corp\n  transition: fade\n---\n# Opening\n\n---\n\n" +
	"<!-- _class: invert -->\n<!-- layout: columns-3 -->\n\n## Three\n\nAlpha\n\n<!-- column -->\n\nBeta\n\n<!-- column -->\n\nGamma\n\n---\n\n" +
	"<!-- _transition: push -->\n<!-- _bg: #f0e0c0 -->\n\n## Code\n\n```go {1|2}\na := 1\nb := 2\n```\n\n> [!WARNING]\n> careful\n\n> [!TIP]\n> nice\n\n---\n\n" +
	"<!-- bg: #102030 -->\n<!-- _band: top banner -->\n\n## Dark\n\nbody\n\n---\n\n<!-- _paginate: false -->\n\n## After\n\nmore\n"

func qa8Section(t *testing.T, out string, n int) string {
	t.Helper()
	start := strings.Index(out, fmt.Sprintf(`id="slide-%d"`, n))
	if start < 0 {
		t.Fatalf("slide %d is missing", n)
	}
	start = strings.LastIndex(out[:start], "<section")
	end := strings.Index(out[start:], "</section>")
	return out[start : start+end]
}

func qa8Var(t *testing.T, out string, slide int, name string) string {
	t.Helper()
	m := regexp.MustCompile(fmt.Sprintf(`#slide-%d\{[^}]*--%s:([^;]+);`, slide, name)).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("slide %d has no --%s rule", slide, name)
	}
	return m[1]
}

func TestQA8ExportCarriesSlideStylesLayoutsAndSteps(t *testing.T) {
	t.Parallel()
	const id = "paper"
	th := themeNamed(id)
	tm := start(t, launch{theme: id, files: map[string]string{"styled.md": qa8StyledDeck}})
	tm.WaitFor("# Opening")
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Exported styled.html")
	path := filepath.Join(tm.Dir(), "exports", "styled.html")
	out := harness.ReadFile(t, path)

	ink := th.On(theme.Text, theme.EditorBG).FG.Hex()
	dark := theme.MustHex("#102030").Hex()
	if got := qa8Var(t, out, 2, "bg"); got != ink {
		t.Fatalf("the inverted slide's paper is %s, want the theme ink %s", got, ink)
	}
	if strings.Contains(out, "#slide-1{") {
		t.Fatalf("an unstyled slide got its own colours")
	}
	spot := theme.MustHex("#f0e0c0").Hex()
	if got := qa8Var(t, out, 3, "bg"); got != spot {
		t.Fatalf("slide 3 paper is %s, want its spot background %s", got, spot)
	}
	for _, n := range []int{4, 5} {
		if got := qa8Var(t, out, n, "bg"); got != dark {
			t.Fatalf("slide %d paper is %s, want the sticky %s", n, got, dark)
		}
		fg, _ := theme.Hex(qa8Var(t, out, n, "fg"))
		if c := theme.Contrast(fg, theme.MustHex(dark)); c < 4.5 {
			t.Fatalf("slide %d text contrast is %.2f on the sticky background", n, c)
		}
	}

	two := qa8Section(t, out, 2)
	for _, want := range []string{`class="slide layout-columns-3 invert"`, `data-transition="fade"`, `<div class="columns many" style="--cols:3">`, "<header>Team Sync</header>", `<span class="page">2 / 5</span>`} {
		if !strings.Contains(two, want) {
			t.Fatalf("slide 2 lacks %q:\n%s", want, two)
		}
	}
	if cols := strings.Count(two, `<div class="column">`); cols != 3 {
		t.Fatalf("slide 2 has %d columns", cols)
	}

	three := qa8Section(t, out, 3)
	for _, want := range []string{`data-steps="2" data-transition="slide-left"`, `<pre class="marked focus" data-marks="0-1">`,
		`<span class="line mark on" data-on="0">`, `<span class="line mark" data-on="1">`,
		`<blockquote class="callout callout-warning tone-warning"`, `<blockquote class="callout callout-tip tone-tip"`, `<svg viewBox="0 0 16 16"`} {
		if !strings.Contains(three, want) {
			t.Fatalf("slide 3 lacks %q:\n%s", want, three)
		}
	}

	four := qa8Section(t, out, 4)
	for _, want := range []string{`class="slide layout-content band-top band-banner"`, `<div class="band-strip top"`, `<div class="banner" style="--banner:`} {
		if !strings.Contains(four, want) {
			t.Fatalf("slide 4 lacks %q:\n%s", want, four)
		}
	}
	banner := regexp.MustCompile(`--banner:(#[0-9a-fA-F]{6});--banner-ink:(#[0-9a-fA-F]{6})`).FindStringSubmatch(four)
	if banner == nil {
		t.Fatalf("banner colours missing:\n%s", four)
	}
	if c := theme.Contrast(theme.MustHex(banner[1]), theme.MustHex(banner[2])); c < 4.5 {
		t.Fatalf("banner text contrast %.2f", c)
	}
	if five := qa8Section(t, out, 5); strings.Contains(five, `class="page"`) || !strings.Contains(five, "<span>corp</span>") {
		t.Fatalf("slide 5 must keep the footer and drop the page number:\n%s", five)
	}
	for _, want := range []string{"@media (prefers-reduced-motion:reduce){.slide{animation:none!important}", "@keyframes mdo-wipe", ".printing pre .line{opacity:1!important"} {
		if !strings.Contains(out, want) {
			t.Fatalf("exported HTML lacks %q", want)
		}
	}

	if chrome := chromePath(); chrome != "" {
		cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox", "--user-data-dir="+t.TempDir(), "--virtual-time-budget=2000", "--dump-dom", "file://"+path+"#3")
		data, err := cmd.Output()
		if err != nil {
			t.Skipf("Chrome could not render the export: %v", err)
		}
		dom := qa8Section(t, string(data), 3)
		if !strings.Contains(dom, " current") || !strings.Contains(dom, `class="line mark on" data-on="0"`) || !strings.Contains(dom, `class="line mark" data-on="1"`) {
			t.Fatalf("opening slide 3 must show the first highlight group:\n%s", dom)
		}
	}
	quit(t, tm)
}

func qa8Pixel(t *testing.T, ppm []byte, x, y int) (r, g, b int) {
	t.Helper()
	var w, h, maxv int
	header := bytes.NewReader(ppm)
	var magic string
	if _, err := fmt.Fscan(header, &magic, &w, &h, &maxv); err != nil || magic != "P6" {
		t.Fatalf("not a PPM: %v", err)
	}
	offset := len(ppm) - header.Len() + 1
	at := offset + (y*w+x)*3
	return int(ppm[at]), int(ppm[at+1]), int(ppm[at+2])
}

func qa8Size(t *testing.T, ppm []byte) (w, h int) {
	t.Helper()
	var magic string
	fmt.Sscan(string(ppm[:min(len(ppm), 64)]), &magic, &w, &h)
	return w, h
}

func qa8Near(r, g, b int, c theme.Color) bool {
	cr, cg, cb := c.RGB8()
	near := func(a int, e uint8) bool { return a-int(e) <= 8 && int(e)-a <= 8 }
	return near(r, cr) && near(g, cg) && near(b, cb)
}

func TestQA8ExportedPDFPagesPrintTheirOwnBackgroundAndBands(t *testing.T) {
	t.Parallel()
	chrome, pdftoppm := chromePath(), ""
	if p, err := exec.LookPath("pdftoppm"); err == nil {
		pdftoppm = p
	}
	if chrome == "" || pdftoppm == "" {
		t.Skip("needs Chrome and pdftoppm")
	}
	const id = "rainbow-dark"
	th := themeNamed(id)
	src := "<!-- _bg: #c02040 -->\n\n# Red page\n\n---\n\n<!-- _band: left -->\n\n## Plain page\n"
	tm := start(t, launch{theme: id, config: "[plugins.export]\nslides_pdf_style = \"theme\"\n", files: map[string]string{"pages.md": src}})
	tm.WaitFor("# Red page")
	runPalette(tm, "slides as pdf", "Deck: Export Slides as PDF")
	tm.WaitFor("Exported pages.pdf", 90*time.Second)
	prefix := filepath.Join(t.TempDir(), "page")
	if out, err := exec.Command(pdftoppm, "-r", "72", filepath.Join(tm.Dir(), "exports", "pages.pdf"), prefix).CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v %s", err, out)
	}
	read := func(n int) []byte {
		matches, _ := filepath.Glob(fmt.Sprintf("%s-*%d.ppm", prefix, n))
		if len(matches) != 1 {
			t.Fatalf("page %d not rasterised: %v", n, matches)
		}
		data, err := os.ReadFile(matches[0])
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	red, plain := read(1), read(2)
	w, h := qa8Size(t, red)
	for _, pt := range [][2]int{{2, 2}, {w - 3, 2}, {w - 3, h - 3}, {w / 2, h - 3}} {
		if r, g, b := qa8Pixel(t, red, pt[0], pt[1]); !qa8Near(r, g, b, theme.MustHex("#c02040")) {
			t.Fatalf("page 1 at %v is rgb(%d,%d,%d), want the slide background #c02040", pt, r, g, b)
		}
	}
	paper := th.Style(theme.EditorBG).BG
	if r, g, b := qa8Pixel(t, plain, w-3, 2); !qa8Near(r, g, b, paper) {
		t.Fatalf("page 2 corner is rgb(%d,%d,%d), want the theme paper %s", r, g, b, paper.Hex())
	}
	stripe := th.Stripes()[0]
	if r, g, b := qa8Pixel(t, plain, 0, h/2); !qa8Near(r, g, b, stripe) {
		t.Fatalf("page 2 left edge is rgb(%d,%d,%d), want the first band stripe %s", r, g, b, stripe.Hex())
	}
	quit(t, tm)
}
