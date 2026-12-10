package images

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const ujLogoNote = "# Logo\n\n```pixels\nsize: 2x2\npalette:\n  .: transparent\n  r: #E40303 red\n---\nrr\nr.\n```\n"

func TestUJImagePickerOffersPixelPicturesAsPNGs(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Handout.md": "\n", "Logo.md": ujLogoNote}, nil)
	tm := open(t, dir, "Handout.md", harness.Launch{})
	runCommand(tm, "Insert Image from File")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("logo")
	tm.WaitFor("pixel picture")
	tm.Press("enter")
	tm.WaitFor("4 selected")
	png := filepath.Join(dir, "assets", "Logo.png")
	tm.WaitForFunc("the PNG on disk", func(*rig.Screen) bool {
		data, err := os.ReadFile(png)
		return err == nil && bytes.HasPrefix(data, []byte("\x89PNG"))
	})
	tm.Press("end")
	waitSaved(t, tm, filepath.Join(dir, "Handout.md"), "![Logo](assets/Logo.png)\n")
	harness.Quit(t, tm)
}
