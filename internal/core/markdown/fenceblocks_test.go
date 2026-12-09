package markdown

import (
	"slices"
	"testing"
)

func TestBlocksCarryTheirContainerPrefix(t *testing.T) {
	cases := []struct {
		name   string
		lines  []string
		prefix string
		body   []string
		back   []string
	}{
		{"quote", []string{"> ```mermaid", "> a", ">", ">   b", "> ```"}, "> ", []string{"a", "", "  b"}, []string{"> a", ">", ">   b"}},
		{"list", []string{"1. step", "", "    ```mermaid", "    a", "", "      b", "    ```"}, "    ", []string{"a", "", "  b"}, []string{"    a", "", "      b"}},
		{"top", []string{"```mermaid", "a", "```"}, "", []string{"a"}, []string{"a"}},
	}
	for _, c := range cases {
		blocks := FencedBlocks(c.lines, "mermaid")
		if len(blocks) != 1 || !blocks[0].Closed {
			t.Fatalf("%s: blocks %+v", c.name, blocks)
		}
		b := blocks[0]
		if b.Prefix != c.prefix {
			t.Errorf("%s: prefix %q, want %q", c.name, b.Prefix, c.prefix)
		}
		body := b.Body(c.lines)
		if !slices.Equal(body, c.body) {
			t.Errorf("%s: body %q, want %q", c.name, body, c.body)
		}
		var back []string
		for _, line := range body {
			back = append(back, b.Indented(line))
		}
		if !slices.Equal(back, c.back) {
			t.Errorf("%s: written back %q, want %q", c.name, back, c.back)
		}
	}
}

func TestClosersFollowCommonMarkIndentRelativeToTheContainer(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		end   int
		shut  bool
	}{
		{"over-indented closer", []string{"```", "a", "    ```", "b"}, 3, false},
		{"three spaces close", []string{"```", "a", "   ```"}, 2, true},
		{"tab is four columns", []string{"```", "a", "\t```"}, 2, false},
		{"list closer may sit at the item indent", []string{"- a", "", "    ```", "    x", "    ```"}, 4, true},
		{"quote broken by a plain line", []string{"> ```", "> x", "plain"}, 1, false},
		{"shorter closer stays inside", []string{"````", "```", "````"}, 2, true},
	}
	for _, c := range cases {
		end, ok := FenceEnd(c.lines, 0)
		if c.lines[0] == "- a" {
			end, ok = FenceEnd(c.lines, 2)
		}
		if !ok || end != c.end {
			t.Errorf("%s: end %d (%v), want %d", c.name, end, ok, c.end)
		}
		blocks := FencedBlocks(c.lines, "")
		if len(blocks) != 1 || blocks[0].Closed != c.shut {
			t.Errorf("%s: blocks %+v, want closed %v", c.name, blocks, c.shut)
		}
	}
}
