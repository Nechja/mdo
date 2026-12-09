package markdown

import (
	"strings"
	"testing"
)

func writeSeesFences(lines []string) []bool {
	inside := make([]bool, len(lines))
	var st State
	for i, line := range lines {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		in := st
		_, st, _ = TokenizeLine(line, next, in)
		_, class := fenceSplit(line, in)
		inside[i] = (in.mode == ModeFence && class != fenceBroken) || st.mode == ModeFence
	}
	return inside
}

func fenceModelAgrees(t *testing.T, doc string) {
	t.Helper()
	lines := strings.Split(doc, "\n")
	write, mask := writeSeesFences(lines), FenceMask(lines)
	for i := range lines {
		if write[i] != mask[i] {
			t.Errorf("line %d %q: Write says inside a fence %v, FenceMask says %v\n%s", i, lines[i], write[i], mask[i], doc)
			return
		}
	}
}

var fenceModelDocs = []string{
	"# x\n> > ```\n> > a\n> > ```\nafter",
	"# x\n> ```\n> a\nplain\n```\nx\n```",
	"# x\n1. Step\n\n    ```\n    a\n    ```\nafter",
	"# x\n```\na\n    ```\nb\n```\nc",
	"# x\n\t```\na\n```",
	"# x\n1. x\n\t```\n\ta\n\t```\nb",
	"# x\n```\n\t```\n```",
	"# x\n```\na\nb",
	"# x\n````\n```\n~~~~\n````\nx",
	"# x\n~~~\n```\n~~~\nx",
	"# x\npara\n    ```\nx\n```",
	"# x\n- a\n```\n  b\n```\nc",
	"# x\n``` a`b\nx\n```",
	"# x\n| a |\n|---|\n| 1 |\n```\n| 2 |\n```",
	"# x\n> - a\n>\n>     ```\n>     x\n>     ```\n> y",
	"# x\n> ```\n> a\n>\n> ```",
	"# x\n- - -\n    ```\nx",
	"# x\n1. a\n\n    ```\n    code\n        ```\n    ```\nz",
	"# x\n1. a\n\n    ```mermaid\n    a\n```\nb",
	"# x\n   ```\n   a\n      ```\n   ```\nc",
	"# x\n> ```\n```\n> ```\nq",
	"# x\na | b\n- | -\n    ```\nz",
	"# x\n| a |\n|---|\n- b\n    ```\nz",
	"# x\npara\n    - item\n    ```\nz",
	"# x\n    - code\n    ```\nz",
	"---\n```\n---\n| a |\n|---|\n| =1 |",
	"# x\n<!-- note\n```\n-->\n```mermaid\na\n```",
	"# x\ntext <!-- open\n```\n-->\nz",
	"# x\n`<!--` code\n```\nin\n```",
	"# x\n[<!--](u)\n```\nin\n```",
	"# x\n<div>\n```\n</div>\n\n```\nin\n```",
	"# x\n$$\n```\n$$\n```\nin\n```",
	"# x\n> <!-- q\n> ```\n> -->",
}

func TestWriteAndFenceMaskAgreeAboutFences(t *testing.T) {
	for _, doc := range fenceModelDocs {
		fenceModelAgrees(t, doc)
	}
}

func FuzzWriteAndFenceMaskAgree(f *testing.F) {
	for _, doc := range fenceModelDocs {
		f.Add(doc)
	}
	f.Fuzz(func(t *testing.T, doc string) {
		if len(doc) > 4096 {
			return
		}
		fenceModelAgrees(t, doc)
	})
}
