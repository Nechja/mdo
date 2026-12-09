package diagrams

import (
	"fmt"
	"testing"

	"mdoffice/e2e/harness"
)

var samples = []struct {
	name, block, mark string
}{
	{"pipeline", pipeline, "Unit tests"},
	{"login", login, "POST /login"},
	{"shop", shop, "LINE_ITEM"},
	{"machine", machine, "Loading"},
}

func TestLooksOfTheFourSampleDiagramsInBothThemesAndSizes(t *testing.T) {
	t.Parallel()
	for _, sample := range samples {
		for _, theme := range []struct{ name, config string }{{"dark", ""}, {"light", lightConfig}} {
			for _, size := range [][2]int{{120, 36}, {200, 60}} {
				name := fmt.Sprintf("%s-%s-%dx%d", sample.name, theme.name, size[0], size[1])
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					tm := open(t, note(sample.block), harness.Launch{Config: theme.config, Cols: size[0], Rows: size[1]})
					tm.WaitFor("to edit")
					tm.SnapshotPNG("write")
					tm.Press(editKey)
					s := tm.WaitFor("Diagrams · ")
					if !s.Contains(sample.mark) {
						t.Fatalf("%s is not drawn in the editor:\n%s", sample.mark, s.Text())
					}
					tm.SnapshotPNG("editor")
					harness.Quit(t, tm)
				})
			}
		}
	}
}
