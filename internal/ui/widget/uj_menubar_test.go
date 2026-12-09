package widget

import "testing"

func TestUJTabMovesBetweenOpenMenus(t *testing.T) {
	probe := &menuProbe{}
	b, _ := newTestBar(probe)
	b.OpenByMnemonic('F')
	b.HandleKey(key("tab"))
	if b.OpenIndex() != 1 {
		t.Fatalf("tab should open the next menu: index=%d", b.OpenIndex())
	}
	b.HandleKey(key("down"))
	b.HandleKey(key("down"))
	b.HandleKey(key("right"))
	b.HandleKey(key("tab"))
	if b.OpenIndex() != 2 || b.Menu().Depth() != 1 {
		t.Fatalf("tab inside a submenu should still move on: index=%d depth=%d", b.OpenIndex(), b.Menu().Depth())
	}
	b.HandleKey(key("shift+tab"))
	b.HandleKey(key("shift+tab"))
	if b.OpenIndex() != 0 {
		t.Fatalf("shift+tab should go back: index=%d", b.OpenIndex())
	}
}
