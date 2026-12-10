package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJInsertImageRefusesANameThatIsNoPicture(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{"Logo.md": "# Logo\n"})
	e := openIn(t, dir, "Handout \n", harness.Launch{})
	e.Press("end")
	e.palette("Insert Image…")
	e.WaitFor("Image path or URL")
	e.Type("photo")
	e.WaitFor("No picture called photo here")
	e.Press("enter")
	e.WaitFor("No picture called photo here")
	e.Press("ctrl+a", "backspace")
	e.Type("logo")
	e.WaitFor("logo is a note · Insert Image from File… makes it a PNG")
	e.Press("enter")
	e.Press("esc")
	e.WaitGone("Image path or URL")
	e.expectRow(0, "Handout")
	e.quit()
}

func TestUJInsertImageWarnsWhenThePictureIsMissing(t *testing.T) {
	t.Parallel()
	e := open(t, "Pic \n", harness.Launch{})
	e.Press("end")
	e.palette("Insert Image…")
	e.WaitFor("Image path or URL")
	e.Type("logo.png")
	e.Press("enter")
	e.expectRow(0, "Pic ![logo](logo.png)")
	e.WaitFor("No picture at logo.png yet")
	e.discard()
}
