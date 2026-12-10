package app

import (
	"errors"
	"strings"
	"testing"
)

func TestUJBinaryLookingFileOpensReadOnlyButLatin1ProseStaysEditable(t *testing.T) {
	program := strings.Repeat("\xde\xad\xbe\xef\x01\x02", 85) + "ZZ"
	latin1 := strings.Repeat("Le th\xe9 \xe9tait froid, et l'\xe9t\xe9 d\xe9j\xe0 fini. ", 20) + "\n"
	files := map[string]string{
		"/vault/program.md": program,
		"/vault/latin1.md":  latin1,
		"/vault/kana.md":    "日本語のノートです。\n",
		"/vault/tabs.md":    "a\tb\r\nc\td\r\n",
	}
	f := newFixture(t, files)
	bin := f.open("/vault/program.md")
	if !bin.LooksBinary() || !bin.Buffer().ReadOnly() {
		t.Fatal("a binary-looking file opened editable")
	}
	if err := f.w.Save(bin); !errors.Is(err, ErrLooksBinary) {
		t.Fatalf("save of a binary-looking file = %v", err)
	}
	wantText(t, "program on disk", f.disk("/vault/program.md"), program)
	for _, name := range []string{"/vault/latin1.md", "/vault/kana.md", "/vault/tabs.md"} {
		d := f.open(name)
		if d.LooksBinary() || d.Buffer().ReadOnly() {
			t.Fatalf("%s: text opened read-only as binary", name)
		}
	}
}
