package export

import (
	"regexp"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func qa2Export(t *testing.T, kind formatKind, src, docDir, target string) string {
	t.Helper()
	var f format
	for _, candidate := range formats {
		if candidate.kind == kind {
			f = candidate
		}
	}
	resolve := func(target, heading string) (string, bool) { return "sub/" + target + ".html", true }
	j := job{
		format: f, lines: strings.Split(src, "\n"), baseDir: docDir, wrap: 80,
		look: Look{Theme: theme.NewRegistry().GetOrDefault("rainbow-light")},
		opts: Options{Name: "Note", LinkExt: "html", Resolve: resolve},
	}
	data, err := j.placedAt(target).render()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestQA2ExportRebasesRelativeImagesAndLinksToTheExportFolder(t *testing.T) {
	src := "![pic](img/a.png) ![web](https://x.org/a.png) ![data](data:image/png;base64,AA==) ![root](/abs/a.png)\n\n" +
		"[doc](other.md#part) [up](../up.md) [anchor](#top) [[Roadmap]] ![q](img/b.png?v=2) [dir](folder/)"
	away := qa2Export(t, formatHTML, src, "/vault/notes", "/vault/out/Note.html")
	expectContains(t, away,
		`<img src="../notes/img/a.png"`, `<img src="https://x.org/a.png"`, `<img src="data:image/png;base64,AA=="`, `<img src="/abs/a.png"`,
		`href="../notes/other.html#part"`, `href="../up.html"`, `href="#top"`, `href="../notes/sub/Roadmap.html"`,
		`<img src="../notes/img/b.png?v=2"`, `href="../notes/folder/"`)
	beside := qa2Export(t, formatHTML, src, "/vault/notes", "/vault/notes/Note.html")
	expectContains(t, beside, `<img src="img/a.png"`, `href="other.html#part"`, `href="sub/Roadmap.html"`, `href="folder/"`)
	deeper := qa2Export(t, formatText, src, "/vault/my notes", "/vault/my notes/print/Note.txt")
	expectContains(t, deeper, "doc (../other.html#part)", "up (../../up.html)")
	spaced := qa2Export(t, formatHTML, "![pic](a.png)", "/vault/my notes", "/elsewhere/Note.html")
	expectContains(t, spaced, `<img src="../vault/my%20notes/a.png"`)
}

func TestQA2PrintedPDFPageUsesAbsoluteImagePaths(t *testing.T) {
	doc := Parse([]string{"![pic](img/a.png) [doc](other.md)"}, Options{Name: "Note", LinkExt: "html", Rebase: rebaser("/vault/notes", "/vault/out", true)})
	expectContains(t, RenderFragment(doc), `<img src="/vault/notes/img/a.png"`, `href="../notes/other.html"`)
}

var qa2StripeSpan = regexp.MustCompile(`<span style="background:(#[0-9a-f]{6})(;box-shadow:inset 0 1px 0 (#[0-9a-f]{6}),inset 0 -1px 0 #[0-9a-f]{6})?"></span>`)

func TestQA2FlagStripesThatMatchThePageGetAHairline(t *testing.T) {
	reg := theme.NewRegistry()
	for _, id := range []string{"trans-light", "nonbinary-light", "agender-dark", "rainbow-light", "trans-dark"} {
		th := reg.GetOrDefault(id)
		for _, look := range []Look{{Theme: th}, {Theme: th, PrintFriendly: true}} {
			page := RenderHTML(parse("# Heading\n\ntext"), look)
			bg := look.background()
			spans := qa2StripeSpan.FindAllStringSubmatch(page, -1)
			if len(spans) != len(th.Stripes()) {
				t.Fatalf("%s: %d stripe spans for %d stripes", id, len(spans), len(th.Stripes()))
			}
			for _, m := range spans {
				fill := theme.MustHex(m[1])
				weak := theme.Contrast(fill, bg) < stripeVisible
				switch {
				case weak && m[3] == "":
					t.Errorf("%s print=%v: stripe %s vanishes on %s with no hairline", id, look.PrintFriendly, m[1], bg.Hex())
				case weak && theme.Contrast(theme.MustHex(m[3]), bg) < 2:
					t.Errorf("%s print=%v: hairline %s is too faint on %s", id, look.PrintFriendly, m[3], bg.Hex())
				case !weak && m[3] != "":
					t.Errorf("%s print=%v: stripe %s is visible but still got a hairline", id, look.PrintFriendly, m[1])
				}
			}
			gradient := look.gradient()
			for _, hex := range regexp.MustCompile(`#[0-9a-f]{6}`).FindAllString(gradient, -1) {
				if c := theme.Contrast(theme.MustHex(hex), bg); c < stripeVisible {
					t.Errorf("%s print=%v: heading rule stop %s is %.2f:1 on the page", id, look.PrintFriendly, hex, c)
				}
			}
		}
	}
}

func TestQA2LooseListsSpaceItemsLikeParagraphs(t *testing.T) {
	got := fragment("- [ ] a\n\n- b\n\n  second para\n- c")
	expectContains(t, got, "<ul class=\"loose\">\n")
	expectContains(t, fragment("- a\n- b"), "<ul>\n<li>a</li>")
	css := Look{Theme: theme.NewRegistry().GetOrDefault("rainbow-light")}.CSS()
	expectContains(t, css, ".loose>li+li{margin-top:1em}", "p{margin:0 0 1em}")
}

func TestQA2PlainTextHeadingsAreUnderlinedToTheirCellWidth(t *testing.T) {
	got := RenderText(parse("# 日本語 title\n\n## Second\n\n### Third\n\n> ## Quoted\n\n- # In list\n\n#\n\nend"), 40)
	want := strings.Join([]string{
		"日本語 title", "============", "",
		"Second", "------", "",
		"Third", ".....", "",
		"> Quoted", "> ------", "",
		"- In list", "  =======", "",
		"end", "",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	long := RenderText(parse("# "+strings.Repeat("word ", 12)), 20)
	for _, line := range strings.Split(strings.TrimSpace(long), "\n") {
		if len([]rune(line)) > 20 {
			t.Errorf("wrapped heading line %q is wider than the page", line)
		}
	}
	if !strings.HasSuffix(long, "word word word word\n"+strings.Repeat("=", 19)+"\n") {
		t.Errorf("a wrapped heading should be underlined to its widest line:\n%s", long)
	}
}
