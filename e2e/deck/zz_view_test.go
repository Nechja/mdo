package deck

import (
	"fmt"
	"os"
	"strconv"
	"testing"
)

func TestZZView(t *testing.T) {
	file := os.Getenv("ZZ_FILE")
	if file == "" {
		t.Skip()
	}
	data, _ := os.ReadFile(file)
	png, _ := os.ReadFile(os.Getenv("ZZ_PNG"))
	cols, _ := strconv.Atoi(os.Getenv("ZZ_COLS"))
	rows, _ := strconv.Atoi(os.Getenv("ZZ_ROWS"))
	n, _ := strconv.Atoi(os.Getenv("ZZ_N"))
	tm := start(t, launch{cols: cols, rows: rows, theme: os.Getenv("ZZ_THEME"), files: map[string]string{"v.md": string(data), "sunset.png": string(png)}, open: "v.md"})
	tm.WaitFor("Ln 1")
	tm.Press("f5")
	for i := 1; i <= n; i++ {
		tm.WaitFor(fmt.Sprintf("%d / %d", i, n))
		tm.WaitStable(300_000_000)
		tm.SnapshotPNG(fmt.Sprintf("s%02d", i))
		tm.Press("right")
	}
}
