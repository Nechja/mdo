package export

import (
	"testing"

	"mdoffice/internal/core/fence"
)

func TestZZFenceDiff(t *testing.T) {
	opens := []string{"```", "```go", "  ```go x", "    ```", "~~~", "~~~ a`b", "```a`b", "````", "\t```", "``", "``` ", "```Go", "``` {.go}", "~~~~py", " ```js title", "```go`"}
	closes := []string{"```", "````", "   ```", "    ```", "\t```", "```  ", "``` x", "~~~", "``", "```\r", "``````", " ~~~~"}
	for _, o := range opens {
		ef, eok := openFence(o)
		ff, fok := fence.Parse(o)
		if eok != fok || (eok && (ef.indent != ff.Indent || ef.lang != ff.Language || len(ef.marker) != ff.Length)) {
			t.Errorf("open %q: export %v %+v, fence %v %+v", o, eok, ef, fok, ff)
		}
		if !eok || !fok {
			continue
		}
		for _, c := range closes {
			if a, b := ef.closes(c), ff.ClosedBy(c); a != b {
				t.Errorf("open %q close %q: export %v fence %v", o, c, a, b)
			}
		}
	}
}
