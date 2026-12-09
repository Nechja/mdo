package mdedit_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJEnterAfterInsertImageConfirmsTheAltText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "assets", "cat.png"), "png")
	e := openIn(t, dir, "A picture: \n", harness.Launch{})
	e.Press("end")
	e.palette("Insert Image…")
	e.WaitFor("Image path or URL")
	e.Type("assets/cat.png")
	e.Press("enter")
	e.expectRow(0, "A picture: ![cat](assets/cat.png)")
	e.selected("3")
	e.Type("Tom")
	e.Press("enter")
	e.Type(" purrs")
	e.expectRow(0, "A picture: ![Tom](assets/cat.png) purrs")
	e.Press("enter")
	e.Type("next")
	e.expectSaved("A picture: ![Tom](assets/cat.png) purrs\nnext\n")
	e.quit()
}

func TestUJEnterAfterInsertLinkMovesPastTheMarkup(t *testing.T) {
	t.Parallel()
	e := open(t, "See \n", harness.Launch{})
	e.Press("end")
	e.palette("Insert Link…")
	e.WaitFor("URL or path")
	e.Type("https://x.example")
	e.Press("enter")
	e.expectRow(0, "See [](https://x.example)")
	e.Type("site")
	e.Press("enter")
	e.Type(" today")
	e.expectSaved("See [site](https://x.example) today\n")
	e.quit()
}

func TestUJEnterAfterInsertImageWithTheAltUntouched(t *testing.T) {
	t.Parallel()
	e := open(t, "Pic \n", harness.Launch{})
	e.Press("end")
	e.palette("Insert Image…")
	e.WaitFor("Image path or URL")
	e.Type("a.png")
	e.Press("enter")
	e.expectRow(0, "Pic ![a](a.png)")
	e.Press("enter")
	e.Type("!")
	e.expectSaved("Pic ![a](a.png)!\n")
	e.quit()
}
