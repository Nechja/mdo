package links_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func readIfAny(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func tinyPNG(t testing.TB) string {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range im.Pix {
		im.Pix[i] = 0xff
	}
	im.Set(1, 1, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestUJFollowingEmbedsFindsAttachmentsLikePicturePreviews(t *testing.T) {
	t.Parallel()
	script, log := openerScript(t)
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "notes", "Talk.md"), "# Talk\n\nslides ![[paper.pdf]] here\n\nfigure ![[diagram.png]] here\n")
	harness.WriteFile(t, filepath.Join(dir, "attachments", "diagram.png"), tinyPNG(t))
	harness.WriteFile(t, filepath.Join(dir, "library", "2024", "paper.pdf"), "%PDF-1.4\n")
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Env: []string{"MDO_OPENER=" + script}, Cols: 120, Rows: 36}, "notes/Talk.md", "# Talk")

	cursorOn(t, tm, "paper.pdf", 2)
	tm.Press("ctrl+]")
	tm.WaitForFunc("the opener to get the pdf", func(*rig.Screen) bool {
		return strings.Contains(readIfAny(log), filepath.Join("library", "2024", "paper.pdf"))
	})

	cursorOn(t, tm, "diagram.png", 2)
	tm.Press("ctrl+]")
	tm.WaitFor("attachments/diagram.png")
	tm.WaitFor("4×4")
	if strings.Contains(readIfAny(log), "diagram.png") {
		t.Fatalf("the picture went to the system opener instead of the viewer: %q", readIfAny(log))
	}
}
