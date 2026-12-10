package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/widget"
)

func confirmsOpen(m *Model) int {
	n := 0
	for _, o := range m.overlays {
		if _, ok := o.spec.Component.(*widget.Confirm); ok {
			n++
		}
	}
	return n
}

func TestUJADialogThatOpensByItselfWaitsForTheOpenPrompt(t *testing.T) {
	h := newHarness(t, map[string]string{"a.md": "alpha\n"})
	answered := ""
	h.m.prompt(shellOwner, plugin.PromptOptions{Title: "Rename", Label: "New name", OnAccept: func(v string) { answered = v }})
	h.m.unprompted = true
	h.m.confirm(shellOwner, plugin.ConfirmOptions{Title: "File changed on disk", Message: "a.md was changed outside MDO."})
	h.m.unprompted = false
	if n := confirmsOpen(h.m); n != 0 {
		t.Fatalf("a dialog opened on top of the prompt being typed into: %d", n)
	}
	h.typeText("b.md")
	h.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if answered != "b.md" {
		t.Fatalf("the prompt lost its answer: %q", answered)
	}
	h.send(h.m.posts.take(true))
	if n := confirmsOpen(h.m); n != 1 {
		t.Fatalf("the waiting dialog did not open after the prompt closed: %d", n)
	}
}

func TestUJDialogsOpenedByTheUserStillChain(t *testing.T) {
	h := newHarness(t, map[string]string{"a.md": "alpha\n"})
	h.m.confirm(shellOwner, plugin.ConfirmOptions{Title: "First", Message: "one"})
	h.m.confirm(shellOwner, plugin.ConfirmOptions{Title: "Second", Message: "two"})
	if n := confirmsOpen(h.m); n != 2 {
		t.Fatalf("a dialog the user asked for was held back: %d", n)
	}
}
