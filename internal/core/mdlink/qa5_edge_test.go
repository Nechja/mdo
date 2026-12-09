package mdlink

import (
	"strings"
	"testing"
)

func TestQA5ByteOrderMarkBeforeFrontMatterIsStillFrontMatter(t *testing.T) {
	d := Parse("\ufeff---\ntitle: BOM\naliases: [b]\ntags: [x]\n---\n# Real\n[[Link]]")
	if !d.FrontMatter.Present || d.FrontMatter.Title != "BOM" || len(d.FrontMatter.Aliases) != 1 || len(d.FrontMatter.Tags) != 1 {
		t.Fatalf("front matter after a BOM was not read: %+v", d.FrontMatter)
	}
	if len(d.Headings) != 1 || d.Headings[0].Text != "Real" || d.Headings[0].Line != 5 {
		t.Fatalf("headings %+v, want only Real on line 5", d.Headings)
	}
	if len(d.Links) != 1 || d.Links[0].Line != 6 {
		t.Fatalf("links %+v", d.Links)
	}
}

func TestQA5ByteOrderMarkBeforeAHeadingKeepsRawColumns(t *testing.T) {
	text := "\ufeff# Title [[Target]]"
	d := Parse(text)
	if len(d.Headings) != 1 || d.Headings[0].Text != "Title [[Target]]" && d.Headings[0].Text != "Title Target" {
		t.Fatalf("a BOM hid the first heading: %+v", d.Headings)
	}
	if len(d.Links) != 1 || text[d.Links[0].Start:d.Links[0].End] != "[[Target]]" {
		t.Fatalf("link columns must index the raw text: %+v", d.Links)
	}
}

func TestQA5FrontMatterWithDashesInsideValues(t *testing.T) {
	d := Parse("---\ntitle: a --- b\nnote: |\n  ---not the end\n---\n# H")
	if !d.FrontMatter.Present || d.FrontMatter.Title != "a --- b" || d.FrontMatter.EndLine != 4 {
		t.Fatalf("front matter %+v", d.FrontMatter)
	}
	if len(d.Headings) != 1 || d.Headings[0].Line != 5 {
		t.Fatalf("headings %+v", d.Headings)
	}
	unclosed := Parse("---\ntitle: x\n# Heading")
	if unclosed.FrontMatter.Present || len(unclosed.Headings) != 1 {
		t.Fatalf("unclosed front matter must read as body: %+v %+v", unclosed.FrontMatter, unclosed.Headings)
	}
}

func TestQA5PathologicalInputDoesNotPanicOrHang(t *testing.T) {
	inputs := []string{
		strings.Repeat(">", 10_000) + " [[deep]]",
		strings.Repeat("[[", 10_000) + strings.Repeat("]]", 10_000),
		strings.Repeat("[", 10_000) + "x" + strings.Repeat("](", 10_000),
		strings.Repeat("[[a#b^c|d]] ", 1<<20/12),
		"```\n[[inside]]\n",
		"<!--\n[[inside]]\n",
		strings.Repeat("#", 10_000) + " x",
		"| a \\| [[b\\|c]] | 日本 |\n|--|--|\n| [[x|y]] | z |",
	}
	for _, in := range inputs {
		d := Parse(in)
		for _, l := range d.Links {
			if l.Start < 0 || l.End > len(in) || l.Start > l.End {
				t.Fatalf("link %+v outside %d bytes", l, len(in))
			}
		}
	}
	if d := Parse("```\n[[inside]]\n"); len(d.Links) != 0 {
		t.Fatalf("a link in an unclosed fence at EOF is code, got %+v", d.Links)
	}
}

func TestQA5WikilinkWithHeadingBlockAndAlias(t *testing.T) {
	cases := []struct {
		text, target, heading, block, alias string
	}{
		{"[[Note#^blk|Shown]]", "Note", "", "blk", "Shown"},
		{"[[#Local Head|x]]", "", "Local Head", "", "x"},
		{"[[Note|alias | with pipe]]", "Note", "", "", "alias | with pipe"},
		{"[[Ñoño (draft)#Über|x]]", "Ñoño (draft)", "Über", "", "x"},
		{"[[Ñoño (draft)#^a-1]]", "Ñoño (draft)", "", "a-1", ""},
	}
	for _, c := range cases {
		d := Parse(c.text)
		if len(d.Links) != 1 {
			t.Errorf("%q: %d links", c.text, len(d.Links))
			continue
		}
		l := d.Links[0]
		if l.Target != c.target || l.Heading != c.heading || l.BlockID != c.block || l.Text != c.alias {
			t.Errorf("%q parsed as target=%q heading=%q block=%q alias=%q", c.text, l.Target, l.Heading, l.BlockID, l.Text)
		}
	}
}
