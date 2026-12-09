package deck

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestZZZerocool(t *testing.T) {
	if os.Getenv("ZZ_ZC") == "" {
		t.Skip()
	}
	src := "---\ntitle: Hack the Deck\ndeck:\n  style: zerocool\n---\n# Hack the Deck\n\n## Slides for people who type fast\n\n---\n## Mainframe access\n\n- Plain text is the ultimate exploit\n- Every slide is a markdown file\n- Nothing to install on the projector\n\n> [!WARNING]\n> Do not try this on a real bank.\n\n---\n<!-- layout: section -->\n# Part two\n\n## The data city\n\n---\n<!-- layout: number -->\n# 1337\n\nlines of plain markdown\n"
	tm := start(t, launch{cols: 120, rows: 36, motion: true, theme: os.Getenv("ZZ_THEME"), files: map[string]string{"z.md": src}})
	tm.WaitFor("Ln 1")
	tm.Press("f5")
	for i := 1; i <= 4; i++ {
		time.Sleep(400 * time.Millisecond)
		tm.SnapshotHTML(fmt.Sprintf("boot-%d", i))
	}
	tm.WaitFor("1 / 4", 10*time.Second)
	time.Sleep(300 * time.Millisecond)
	tm.SnapshotHTML("title")
	for n := 2; n <= 4; n++ {
		tm.Press("right")
		time.Sleep(250 * time.Millisecond)
		tm.SnapshotHTML(fmt.Sprintf("mid-%d", n))
		tm.WaitFor(fmt.Sprintf("%d / 4", n), 10*time.Second)
		time.Sleep(1200 * time.Millisecond)
		tm.SnapshotHTML(fmt.Sprintf("slide-%d", n))
	}
}
