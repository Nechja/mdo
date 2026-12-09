package printpage

import (
	"strings"
	"testing"
)

func TestOfflinePagesNeverAskTheWebForPictures(t *testing.T) {
	page := `<p><img src="https://tracker.example/pixel.gif" alt="a"> <IMG alt="b" SRC='http://example.org/b.png'> <img src="//cdn.example/c.png"> <img src="pics/local.png"> <img src="data:image/png;base64,AAAA"> <a href="https://example.org">link</a></p>`
	out := Offline(page)
	for _, gone := range []string{"tracker.example", "example.org/b.png", "cdn.example"} {
		if strings.Contains(out, gone) {
			t.Errorf("the offline page still loads %s:\n%s", gone, out)
		}
	}
	for _, kept := range []string{`src="pics/local.png"`, `src="data:image/png;base64,AAAA"`, `href="https://example.org"`} {
		if !strings.Contains(out, kept) {
			t.Errorf("the offline page lost %s:\n%s", kept, out)
		}
	}
	if n := strings.Count(out, `data-remote="blocked"`); n != 3 {
		t.Errorf("%d web pictures replaced, want 3:\n%s", n, out)
	}
}
