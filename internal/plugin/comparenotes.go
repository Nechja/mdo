package plugin

import "slices"

type CompareNote func(before, after string) string

type CompareNotes struct {
	notes []*CompareNote
}

const compareNotesKey = "plugin.compare-notes"

func CompareNotesOf(h sharer) *CompareNotes {
	return sharedOf(h, compareNotesKey, func() *CompareNotes { return &CompareNotes{} })
}

func (c *CompareNotes) Add(note CompareNote) (remove func()) {
	entry := &note
	c.notes = append(c.notes, entry)
	return func() { c.notes = slices.DeleteFunc(c.notes, func(n *CompareNote) bool { return n == entry }) }
}

func (c *CompareNotes) For(before, after string) string {
	for _, note := range c.notes {
		if text := (*note)(before, after); text != "" {
			return text
		}
	}
	return ""
}
