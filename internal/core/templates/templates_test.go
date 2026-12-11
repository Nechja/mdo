package templates

import "testing"

func TestTemplateBlockIsStrippedAndTheRestOfTheFrontMatterKept(t *testing.T) {
	text := "---\ntemplate:\n  name: Weekly Review\n  kind: note\n  description: \"what moved, what is stuck\"\n  folder: /Reviews/\n  order: 7\ntags: [review]\ntitle: Week\n---\n# {{title}}\n"
	got := Parse("weekly", text)
	if got.Name != "Weekly Review" || got.Kind != Note || got.Description != "what moved, what is stuck" || got.Folder != "Reviews" || got.Order != 7 {
		t.Fatalf("block not read: %+v", got)
	}
	if want := "---\ntags: [review]\ntitle: Week\n---\n# {{title}}\n"; got.Body != want {
		t.Fatalf("body %q, want %q", got.Body, want)
	}
}

func TestAFrontMatterHoldingOnlyTheBlockDisappears(t *testing.T) {
	got := Parse("Costs", "---\ntemplate:\n  kind: sheet\n---\n# Costs\n\n| A |\n| - |\n")
	if got.Body != "# Costs\n\n| A |\n| - |\n" || got.Kind != Sheet || got.Name != "Costs" {
		t.Fatalf("%+v", got)
	}
}

func TestOldTemplatesKeepTheirFolderHintAndText(t *testing.T) {
	cases := map[string][2]string{
		"# {{title}}\n\nNo front matter.\n":                   {"# {{title}}\n\nNo front matter.\n", ""},
		"---\nfolder: Clients/Letters\n---\nDear {{name}},\n": {"Dear {{name}},\n", "Clients/Letters"},
		"---\ntags: [x]\nfolder: \"Inbox/\"\n---\nBody\n":     {"---\ntags: [x]\n---\nBody\n", "Inbox"},
		"---\nfolder: ../outside\n---\nBody\n":                {"Body\n", ""},
		"---\ntemplate: daily\naliases: []\n---\nKeep me\n":   {"---\ntemplate: daily\naliases: []\n---\nKeep me\n", ""},
		"---\ntemplate:\nnext: value\n---\nTemplater style\n": {"---\ntemplate:\nnext: value\n---\nTemplater style\n", ""},
	}
	for text, want := range cases {
		got := Parse("Old", text)
		if got.Body != want[0] || got.Folder != want[1] || got.Kind != Note || got.Name != "Old" {
			t.Errorf("Parse(%q) = body %q folder %q kind %q, want %q %q", text, got.Body, got.Folder, got.Kind, want[0], want[1])
		}
	}
}

func TestDeckFrontMatterMakesADeckUnlessTheBlockSaysOtherwise(t *testing.T) {
	if got := Parse("Talk", "---\ndeck:\n  paginate: true\n---\n# Hi\n"); got.Kind != Deck {
		t.Fatalf("deck: front matter should infer a deck, got %q", got.Kind)
	}
	if got := Parse("Talk", "---\ntemplate:\n  kind: learn\ndeck:\n  paginate: true\n---\n# Hi\n"); got.Kind != Learn || got.Body != "---\ndeck:\n  paginate: true\n---\n# Hi\n" {
		t.Fatalf("%+v", got)
	}
}

func TestYourTemplateShadowsTheBuiltinOfTheSameName(t *testing.T) {
	mine := Parse("budget", "---\ntemplate:\n  name: BUDGET\n  kind: sheet\n---\n# Mine\n")
	mine.ID = "/notes/templates/budget.md"
	merged := Merge([]Template{mine}, Builtins())
	sheets := OfKind(merged, Sheet)
	if len(sheets) == 0 || sheets[0].ID != mine.ID {
		t.Fatalf("your sheet template should come first among the sheets: %+v", sheets)
	}
	for _, t2 := range merged {
		if t2.Builtin && t2.Name == "Budget" {
			t.Fatalf("the built-in Budget is still listed next to yours")
		}
	}
	if len(merged) != len(Builtins()) {
		t.Fatalf("shadowing should replace one entry: %d vs %d", len(merged), len(Builtins()))
	}
}
