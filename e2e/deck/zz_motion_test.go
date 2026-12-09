package deck

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestZZMotion(t *testing.T) {
	names := strings.Fields(os.Getenv("ZZ_TRANS"))
	if len(names) == 0 {
		t.Skip()
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			src := "---\ndeck:\n  theme: " + os.Getenv("ZZ_DECKTHEME") + "\n---\n# Old slide\n\n- alpha point\n- beta point\n\n---\n<!-- _transition: " + name + " 3s linear -->\n<!-- _bg: gradient -->\n## New slide arrives\n\nThe quick brown fox jumps over the lazy dog.\n\n```go\nfunc main() {}\n```\n"
			tm := start(t, launch{cols: 100, rows: 30, motion: true, theme: os.Getenv("ZZ_THEME"), files: map[string]string{"m.md": src}})
			tm.WaitFor("Ln 1")
			tm.Press("f5")
			tm.WaitFor("1 / 2")
			tm.Press("right")
			for i := 1; i <= 4; i++ {
				time.Sleep(550 * time.Millisecond)
				tm.SnapshotHTML(fmt.Sprintf("%s-%d", name, i))
			}
		})
	}
}
