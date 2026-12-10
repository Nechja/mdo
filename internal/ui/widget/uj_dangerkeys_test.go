package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJTypingNeverPressesADestructiveButton(t *testing.T) {
	dialogs := [][]plugin.Button{
		{{Label: "Save", Default: true}, {Label: "Don't Save", Danger: true}, {Label: "Cancel"}},
		{{Label: "Restore", Default: true}, {Label: "Discard", Danger: true}},
		{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
		{{Label: "Delete Anyway", Danger: true}, {Label: "Keep", Default: true}},
	}
	for _, buttons := range dialogs {
		var events []string
		c := confirmWith(buttons, &events)
		for _, r := range "Today I continue the draft, deleting nothing" {
			if len(events) > 0 {
				break
			}
			c.HandleKey(typed(string(r)))
		}
		for _, e := range events {
			if i := choiceIndex(e); i >= 0 && buttons[i].Danger {
				t.Fatalf("typing pressed %q: %s", buttons[i].Label, strings.Join(events, ","))
			}
		}
	}
}

func choiceIndex(event string) int {
	rest, ok := strings.CutPrefix(event, "choice:")
	if !ok || rest == "-1" {
		return -1
	}
	return int(rest[0] - '0')
}

func TestUJEnterNeverDefaultsToADestructiveButton(t *testing.T) {
	var events []string
	c := confirmWith([]plugin.Button{{Label: "Replace", Danger: true, Default: true}, {Label: "Cancel"}}, &events)
	c.HandleKey(key("enter"))
	if got := strings.Join(events, ","); got != "close,choice:1" {
		t.Fatalf("enter on a dialog whose default is destructive: %s", got)
	}
}
