package deck

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestZZExplore(t *testing.T) {
	src := os.Getenv("EXPLORE_FILE")
	if src == "" {
		t.Skip()
	}
	data, _ := os.ReadFile(src)
	cols, _ := strconv.Atoi(os.Getenv("EXPLORE_COLS"))
	rows, _ := strconv.Atoi(os.Getenv("EXPLORE_ROWS"))
	if cols == 0 {
		cols, rows = 120, 36
	}
	count := strings.Count("\n"+string(data), "\n---\n")
	tm := start(t, launch{files: map[string]string{"x.md": string(data)}, open: "x.md", cols: cols, rows: rows, theme: os.Getenv("EXPLORE_THEME")})
	tm.WaitFor("Ln 1")
	tm.Press("f5")
	tm.WaitFor(" / ")
	steps, _ := strconv.Atoi(os.Getenv("EXPLORE_STEPS"))
	for i := 0; i < count+steps+1; i++ {
		tm.SnapshotPNG(fmt.Sprintf("s%02d", i))
		tm.Press("right")
		tm.WaitStable(150 * time.Millisecond)
	}
	tm.Press("esc")
	quit(t, tm)
}
