package export

import (
	"strings"
	"testing"
)

func TestUJCitationsExportAsANumberedReferenceList(t *testing.T) {
	lines := []string{"Moisture matters[^lee2019] and so does soil[^smith2020], as before[^lee2019].", "", "[^lee2019]: Lee, K. (2019). Wheat in dry years.", "[^smith2020]: Smith, J. (2020). Soil moisture."}
	page := RenderFragment(Parse(lines, Options{}))
	for _, want := range []string{`href="#fn-1">1</a>`, `href="#fn-2">2</a>`, `<li id="fn-1">Lee, K. (2019)`, `<li id="fn-2">Smith, J. (2020)`} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in\n%s", want, page)
		}
	}
	if strings.Count(page, `<li id="fn-`) != 2 {
		t.Fatalf("a reference cited twice is listed twice:\n%s", page)
	}
	text := RenderText(Parse(lines, Options{}), 80)
	if !strings.Contains(text, "[1] Lee, K. (2019)") || !strings.Contains(text, "[2] Smith, J. (2020)") {
		t.Fatalf("the plain text export lacks the numbered references:\n%s", text)
	}
}

func TestUJACitationSharedByChaptersIsListedOnce(t *testing.T) {
	lines := compiled(
		[]string{"First[^lee2019] and own[^1].", "", "[^lee2019]: Lee, K. (2019). Wheat in dry years.", "[^1]: Chapter one aside."},
		[]string{"Again[^lee2019] and own[^1].", "", "[^lee2019]: Lee, K. (2019). Wheat in dry years.", "[^1]: Chapter two aside."},
	)
	page := RenderFragment(Parse(lines, Options{Within: inSet}))
	if n := strings.Count(page, "Lee, K. (2019)"); n != 1 {
		t.Fatalf("the shared reference is listed %d times:\n%s", n, page)
	}
	if !strings.Contains(page, "Chapter one aside.") || !strings.Contains(page, "Chapter two aside.") {
		t.Fatalf("a chapter's own footnote was merged away:\n%s", page)
	}
	if strings.Count(page, `href="#fn-1">1</a>`) != 2 {
		t.Fatalf("both chapters should point at the one reference:\n%s", page)
	}
}
