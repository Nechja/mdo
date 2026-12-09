package ui

import (
	"testing"

	"mdoffice/internal/core/buffer"
)

func TestUJSuggestedFileNameNamesSheetsAndPictures(t *testing.T) {
	cases := map[string]string{
		"| Item | Qty | Price |\n|---|---|---|\n| | | |\n": "Spreadsheet",
		"```pixels\n....\n```\n":                           "Picture",
		"# Flowchart\n\n```mermaid\nflowchart TD\n```\n":   "Flowchart",
		"```go\nfmt.Println()\n```\n":                      "go",
	}
	for text, want := range cases {
		buf := buffer.NewFromBytes([]byte(text), buffer.Options{TabWidth: 4})
		if got := suggestedFileName(buf, "Untitled-1"); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestUJSaveAsAddsMarkdownExtensionOnlyWhenMissing(t *testing.T) {
	cases := map[string]string{
		"plain":           "plain.md",
		"projects/new":    "projects/new.md",
		"notes.txt":       "notes.txt",
		"Plan.md":         "Plan.md",
		"Release v1.2":    "Release v1.2.md",
		"Meeting 3.5 min": "Meeting 3.5 min.md",
		"data.csv":        "data.csv",
	}
	for in, want := range cases {
		if got := withMarkdownExtension(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
