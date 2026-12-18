package voice

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHeadingAtFindsNearestPrecedingHeading(t *testing.T) {
	lines := []string{
		"# Root",
		"intro",
		"## Section A",
		"#not-a-heading",
		"body",
		"### Sub",
		"end",
	}
	at := func(i int) string { return lines[i] }

	cases := []struct {
		line int
		want string
	}{
		{0, "Root"},
		{1, "Root"},
		{4, "Section A"},
		{6, "Sub"},
		{99, "Sub"},
	}
	for _, c := range cases {
		if got := HeadingAt(len(lines), at, c.line); got != c.want {
			t.Errorf("HeadingAt(%d) = %q, want %q", c.line, got, c.want)
		}
	}
}

func TestDescribeLocationCoversDialogsFocusNotePanelsAndAlerts(t *testing.T) {
	snap := ScreenSnapshot{
		Focus: FocusInfo{Kind: "editor"},
		ActiveNote: &NoteLocation{
			Name:           "plan.md",
			Modified:       true,
			Line:           12,
			Column:         4,
			LineCount:      40,
			SelectionChars: 18,
			Heading:        "Milestones",
		},
		Tabs:      []string{"plan.md", "notes.md"},
		ActiveTab: 0,
		Dialogs:   []DialogInfo{{Title: "Save Changes?", Modal: true}},
		Toasts: []ToastInfo{
			{Level: "info", Text: "Saved earlier"},
			{Level: "error", Text: "Sync failed"},
		},
		Regions: []ScreenRegion{
			{Kind: "left", Name: "Files"},
			{Kind: "editor", Name: "Editor"},
			{Kind: "right", Name: "Outline"},
		},
	}

	got := DescribeLocation(snap)
	for _, want := range []string{
		"Modal dialog open: Save Changes?.",
		"Editing plan.md, unsaved, line 12 of 40, column 4, under heading Milestones, 18 characters selected.",
		"Tab 1 of 2.",
		"Open panels: Files, Outline.",
		"Error: Sync failed.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("DescribeLocation missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "Saved earlier") {
		t.Errorf("DescribeLocation should skip info toast: %q", got)
	}
}

func TestBuildScreenSummaryPrioritizesDialogsAndTopOfEditor(t *testing.T) {
	longBody := "TOP_HEADING_VISIBLE\n" + strings.Repeat("middle line content here\n", 300) + "BOTTOM_TAIL_MARKER\n"
	snap := ScreenSnapshot{
		Focus:      FocusInfo{Kind: "editor", Label: "notes.md"},
		ActiveNote: &NoteLocation{Name: "notes.md", Modified: true, Line: 1, Column: 1, LineCount: 302},
		Tabs:       []string{"notes.md"},
		Dialogs:    []DialogInfo{{Title: "Confirm Delete", Modal: true, Body: "Delete file? Yes No"}},
		Toasts:     []ToastInfo{{Level: "error", Text: "Disk full"}},
		Regions: []ScreenRegion{
			{Kind: "editor", Name: "Editor", Text: longBody},
			{Kind: "left", Name: "Files", Text: "notes.md\ntodo.md\n" + strings.Repeat("extra.md\n", 200)},
		},
		Status: "Ln 1, Col 1",
	}

	inst, prompt := BuildScreenSummary(snap, SummaryQuick, 900)
	if inst != QuickSummaryInstructions {
		t.Fatalf("unexpected quick instructions")
	}
	if len(prompt) > 900 {
		t.Fatalf("prompt len = %d, want <= 900", len(prompt))
	}
	for _, want := range []string{"Confirm Delete", "Disk full", "TOP_HEADING_VISIBLE", "Files"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Index(prompt, "Confirm Delete") > strings.Index(prompt, "TOP_HEADING_VISIBLE") {
		t.Errorf("dialog should appear before editor content")
	}
	if strings.Contains(prompt, "BOTTOM_TAIL_MARKER") {
		t.Errorf("tail marker should have been truncated from head-preserving editor text")
	}
}

func TestBuildScreenSummaryDetailedAndFallback(t *testing.T) {
	snap := ScreenSnapshot{Fallback: "│ Welcome to mdo │\nOpen a folder"}
	inst, prompt := BuildScreenSummary(snap, SummaryDetailed, 0)
	if inst != DetailedSummaryInstructions {
		t.Fatalf("unexpected detailed instructions")
	}
	if !strings.Contains(prompt, "Welcome to mdo") {
		t.Fatalf("fallback missing from prompt: %q", prompt)
	}
	if _, empty := BuildScreenSummary(ScreenSnapshot{}, SummaryQuick, 0); empty != "" {
		t.Fatalf("empty snapshot produced %q", empty)
	}

	multi := strings.Repeat("é", 20)
	if got := truncateHead(multi, 5); !utf8.ValidString(got) || len(got) > 5 {
		t.Fatalf("truncateHead broke UTF-8: %q (valid=%v len=%d)", got, utf8.ValidString(got), len(got))
	}
}
