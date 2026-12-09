package images

import "testing"

func TestLoadsNobodyDrawsAreForgottenAfterAFewGenerations(t *testing.T) {
	p := New()
	shown := &load{key: "shown", done: true}
	typed := &load{key: "half-typed", done: true}
	busy := &load{key: "busy", pending: true}
	for _, l := range []*load{shown, typed, busy} {
		p.loads[l.key] = l
	}
	for range forgetAfter + 2 {
		p.touch(shown)
		p.tick()
	}
	if p.loads["half-typed"] != nil {
		t.Fatal("a load no picture drew for several generations is still held")
	}
	if p.loads["shown"] != shown || p.loads["busy"] != busy {
		t.Fatalf("a drawn or still-decoding load was dropped: %v", p.loads)
	}
	delete(p.loads, "shown")
	p.touch(shown)
	if p.loads["shown"] != shown {
		t.Fatal("drawing a forgotten load should put it back so it is rechecked")
	}
}
