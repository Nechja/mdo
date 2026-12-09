package export

import (
	"strings"
	"testing"
)

func TestPicturesTheVaultCheckRefusesBecomePlaceholders(t *testing.T) {
	asked := map[string]bool{}
	doc := Parse(strings.Split("![key](logo.png) ![ok](pics/ok.png) ![web](https://example.org/w.png) ![abs](/home/me/.ssh/id.png)", "\n"), Options{
		Name: "Note", LinkExt: "html",
		Picture: func(href string) bool {
			asked[href] = true
			return href == "pics/ok.png"
		},
	})
	out := RenderFragment(doc)
	expectContains(t, out, `<img src="pics/ok.png" alt="ok">`, `<img src="https://example.org/w.png" alt="web">`, `class="missing-picture"`)
	expectAbsent(t, out, `src="logo.png"`, `src="/home/me/.ssh/id.png"`)
	if asked["https://example.org/w.png"] {
		t.Error("a web picture went through the local file check")
	}
	if !asked["logo.png"] || !asked["/home/me/.ssh/id.png"] {
		t.Errorf("local pictures were not checked: %v", asked)
	}
}

func TestExportedLinksKeepOnlyWebMailAndLocalTargets(t *testing.T) {
	out := fragment("[a](\x01javascript:alert(1)) [b](file:///etc/passwd) [c](https://example.org) [d](mailto:x@y.z) [e](other.html)")
	expectAbsent(t, out, "javascript:", "file:///etc/passwd")
	expectContains(t, out, `href="https://example.org"`, `href="mailto:x@y.z"`, `href="other.html"`)
}
