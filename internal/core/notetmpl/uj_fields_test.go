package notetmpl

import (
	"slices"
	"testing"
)

func TestUJFieldsListsCustomFieldsWithTitleFirst(t *testing.T) {
	got := Fields("Client: {{client}}\n# {{ title }}\n{{date}} {{date:YYYY}} {{time}} {{cursor}} {{open_tasks}}\n{{client}} {{project}}")
	if want := []string{"title", "client", "project"}; !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}
