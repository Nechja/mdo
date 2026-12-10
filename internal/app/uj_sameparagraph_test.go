package app

import "testing"

func TestOutsideEditToTheSameParagraphAsksInsteadOfMergingSilently(t *testing.T) {
	for name, outside := range map[string]string{
		"other sentence of the line":  "# One\n\nShe left at dawn. The road was long and dry.\nIt rained.\n\nEnd.\n",
		"other line of the paragraph": "# One\n\nShe left at dawn. The road was long.\nIt rained hard.\n\nEnd.\n",
	} {
		f := newFixture(t, map[string]string{"/vault/c.md": "# One\n\nShe left at dawn. The road was long.\nIt rained.\n\nEnd.\n"})
		d := f.open("/vault/c.md")
		insertAt(t, d, 2, 16, " alone")
		if err := f.w.Save(d); err != nil {
			t.Fatal(err)
		}
		saved := d.Buffer().Text()
		f.write("/vault/c.md", outside)
		if got := f.w.CheckExternalChanges(); len(got) != 1 {
			t.Fatalf("%s: same-paragraph merge written without asking", name)
		}
		wantText(t, name+" disk", f.disk("/vault/c.md"), outside)
		wantText(t, name+" buffer", d.Buffer().Text(), saved)
		if !d.SavedEditsAtRisk() {
			t.Fatalf("%s: not flagged as saved text at risk", name)
		}
		r, err := f.w.MergeWithDisk(d)
		if err != nil || r.Conflicts != 0 {
			t.Fatalf("%s: merge = %+v %v", name, r, err)
		}
	}
}
