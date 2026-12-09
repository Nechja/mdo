package markdown

import "testing"

func TestCachedFencesFollowTheVersion(t *testing.T) {
	src := Lines{"```mermaid", "a", "```", "", "```pixels", "b", "```"}
	c := NewCache(src)
	if got := c.FencedBlocks(1, "mermaid"); len(got) != 1 || got[0].Start != 0 {
		t.Fatalf("mermaid blocks %+v", got)
	}
	if got := c.FencedBlocks(1, "pixels"); len(got) != 1 || got[0].Start != 4 {
		t.Fatalf("pixels blocks %+v", got)
	}
	src[0] = "plain"
	if got := c.FencedBlocks(1, "mermaid"); len(got) != 1 {
		t.Fatal("the same version reuses the blocks it found")
	}
	if got := c.FencedBlocks(2, "mermaid"); len(got) != 0 {
		t.Fatalf("a new version finds the blocks again: %+v", got)
	}
}
