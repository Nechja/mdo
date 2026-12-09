package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJWriteShowsThePictureWithItsTextFolded(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{Config: "[plugins.pixels]\nfold_source = true\n"})
	tm.WaitFor("8×6 · 3 colours · Alt+U to paint")
	tm.WaitFor("After the drawing.")
	tm.ExpectNoText("#E40303")
	tm.ExpectNoText(".rr.....")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("5")
	tm.Press("enter")
	tm.WaitFor("Ln 5, Col 1")
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	tm.Press("esc")
	tm.WaitGone("Zoom ")
	tm.WaitFor("Ln 5, Col 1")
	tm.WaitFor("After the drawing.")
	tm.ExpectNoText("#E40303")
	tm.Press("alt+}")
	tm.WaitFor("#E40303")
	tm.WaitFor(".rr.....")
	tm.Press("alt+{")
	tm.WaitGone("#E40303")
	tm.Press("down")
	tm.WaitFor("Ln 19, Col 1")
	tm.ExpectNoText("size: 8x6")
	harness.Quit(t, tm)
}

func TestUJWriteFoldsCleanPicturesByDefaultButNotBrokenOnes(t *testing.T) {
	t.Parallel()
	broken := strings.Replace(strings.Replace(artBlock, "....gg..", "..z.gg..", 1), "#008026", "#00802", 1)
	content := artHeader + broken + "\nBetween.\n\n" + strings.Replace(artBlock, "#E40303", "#E40304", 1) + artFooter
	tm := harness.Start(t, harness.Launch{Cmd: pixelsBinary, Dir: vaultWith(t, map[string]string{"Art.md": content}), Args: []string{"Art.md"}, Rows: 50})
	tm.WaitFor("After the drawing.")
	tm.WaitFor(`colour "#00802" must look like #RGB or #RRGGBB`)
	tm.WaitFor("..z.gg..")
	tm.ExpectNoText("#E40304")
	harness.Quit(t, tm)
}
