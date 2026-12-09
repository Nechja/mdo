package deck

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const exportSource = "---\ntitle: Export <b>check</b>\n---\n# Export Check\n\nintro\n\n---\n\n## Lists & <script>alert(1)</script>\n\n- bullet one\n  - nested bullet\n- bullet two\n3. third\n4. fourth\n\nText with <img src=x onerror=alert(2)> and a [bad](javascript:alert(3)) link.\n\n```html\n<script>alert(\"code\")</script>\n```\n\n<!-- notes: secret <b>notes</b> -->\n\n---\n\n## Art\n\n```pixels\nsize: 64x64\npalette:\n  .: transparent\n  r: #E40303\n---\n" + "rrrr\n" + "```\n\n![rel](images/pic.png)\n"

func chromePath() string {
	if p := os.Getenv("MDO_E2E_CHROME"); p != "" {
		return p
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func TestQAExportedHTMLIsSafeOrderedAndPrintable(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{theme: "trans-light", files: map[string]string{"export.md": exportSource}})
	tm.WaitFor("# Export Check")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Exported 3 slides to exports/export.html")
	path := filepath.Join(tm.Dir(), "exports", "export.html")
	out := harness.ReadFile(t, path)
	for _, want := range []string{
		"<title>Export &lt;b&gt;check&lt;/b&gt;</title>",
		"&lt;</span><span class=\"tg\">script</span>",
		"<aside class=\"notes\" hidden>secret &lt;b&gt;notes&lt;/b&gt;</aside>",
		`<a href="#">bad</a>`,
		`<ol class="" start="3">`,
		`<img src="images/pic.png" alt="rel">`,
		"figure img{max-width:100%;max-height:60vh;width:auto;height:auto",
		"image-rendering:pixelated",
		".slide footer{position:absolute;",
		"overflow:hidden;break-after:page",
		"break-after:page",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("exported HTML lacks %q", want)
		}
	}
	if got := strings.Count(out, "<script"); got != 1 {
		t.Fatalf("%d script elements, want only the navigation script", got)
	}
	for _, leak := range []string{"onerror", "javascript:", "alert(1)</script>", "<b>"} {
		if strings.Contains(out, leak) {
			t.Fatalf("exported HTML contains %q", leak)
		}
	}
	list := out[strings.Index(out, "<ul"):strings.Index(out, "</ol>")]
	if strings.Count(list, "<ul") != 2 || strings.Count(list, "</ul>") != 2 || strings.Index(list, "third") < strings.LastIndex(list, "</ul>") {
		t.Fatalf("ordered items must follow the closed bullet list:\n%s", list)
	}
	title := regexp.MustCompile(`--title:linear-gradient\(90deg,([^)]*)\)`).FindStringSubmatch(out)
	if title == nil || strings.Contains(strings.ToUpper(title[1]), "#FFFFFF") {
		t.Fatalf("the title gradient must stay legible on a light page: %v", title)
	}

	chrome := chromePath()
	if chrome == "" {
		t.Log("no Chrome found, skipping the rendered checks")
		quit(t, tm)
		return
	}
	dom := func(hash string) string {
		t.Helper()
		cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox", "--user-data-dir="+t.TempDir(), "--virtual-time-budget=2000", "--dump-dom", "file://"+path+hash)
		data, err := cmd.Output()
		if err != nil {
			t.Skipf("Chrome could not render the export: %v", err)
		}
		return string(data)
	}
	current := regexp.MustCompile(`<section class="slide layout-\w+ current" id="slide-(\d)"`)
	for hash, want := range map[string]string{"": "1", "#2": "2", "#3": "3", "#99": "3"} {
		got := current.FindAllStringSubmatch(dom(hash), -1)
		if len(got) != 1 || got[0][1] != want {
			t.Fatalf("opening %q shows %v, want slide %s only", hash, got, want)
		}
	}
	quit(t, tm)
}
