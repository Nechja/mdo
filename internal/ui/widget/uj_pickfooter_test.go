package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJFooterActionIsNotAVersionRow(t *testing.T) {
	ran, accepted := false, ""
	p := NewPicker(plugin.PickOptions{
		Items:    []plugin.PickItem{{Label: "Today 09:00"}, {Label: "Yesterday"}},
		Actions:  []plugin.PickAction{{Label: "Also back up with git", Detail: "Set Up Backup…", Key: "ctrl+b", Run: func() { ran = true }}},
		OnAccept: func(item plugin.PickItem) { accepted = item.Label },
	}, nil)
	f := newFrame(80, 12)
	p.Draw(f.Canvas(), true)
	text := f.PlainText()
	if !strings.Contains(text, "Ctrl+B") || !strings.Contains(text, "Set Up Backup…") {
		t.Fatalf("footer action not shown:\n%s", text)
	}
	for range 5 {
		p.HandleKey(key("down"))
	}
	p.HandleKey(key("enter"))
	if ran || accepted != "Yesterday" {
		t.Fatalf("Down/Enter reached the footer action: ran=%v accepted=%q", ran, accepted)
	}
	q := NewPicker(plugin.PickOptions{
		Items:   []plugin.PickItem{{Label: "Today 09:00"}},
		Actions: []plugin.PickAction{{Label: "Also back up with git", Key: "ctrl+b", Run: func() { ran = true }}},
	}, nil)
	q.HandleKey(key("ctrl+b"))
	if !ran {
		t.Fatal("the footer key did not run the action")
	}
}
