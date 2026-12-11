package git

import (
	"errors"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
)

type lensDoc struct {
	path    string
	buf     *buffer.Buffer
	binary  bool
	virtual string
}

func (d *lensDoc) ID() int                     { return 1 }
func (d *lensDoc) Path() string                { return d.path }
func (d *lensDoc) Name() string                { return d.path }
func (d *lensDoc) Untitled() bool              { return false }
func (d *lensDoc) Modified() bool              { return d.buf.Modified() }
func (d *lensDoc) Buffer() *buffer.Buffer      { return d.buf }
func (d *lensDoc) Markdown() *markdown.Cache   { return nil }
func (d *lensDoc) Apply(e []buffer.Edit) error { return d.buf.ApplyEdits(e) }
func (d *lensDoc) LooksBinary() bool           { return d.binary }
func (d *lensDoc) Virtual() string             { return d.virtual }
func (d *lensDoc) ReplaceLines(first, last int, lines []string) error {
	end := buffer.Pos{Line: last, Col: len(d.buf.Line(last))}
	return d.Apply([]buffer.Edit{{Range: buffer.Range{Start: buffer.Pos{Line: first}, End: end}, Text: strings.Join(lines, "\n")}})
}

const conflicted = "<<<<<<< HEAD\nmine\n=======\ntheirs\n>>>>>>> topic\n"

func TestUJLensNeverEditsAReadOnlyFileExceptALockfileInViewMode(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		binary  bool
		virtual string
		edits   bool
	}{
		{"lockfile in view mode", "/repo/web/package-lock.json", false, "", true},
		{"cargo lockfile in view mode", "/repo/Cargo.lock", false, "", true},
		{"binary file", "/repo/assets/logo.dat", true, "", false},
		{"binary lockfile", "/repo/yarn.lock", true, "", false},
		{"refused utf-16 note", "/repo/notes/plan.md", true, "", false},
		{"ordinary file in view mode", "/repo/src/main.go", false, "", false},
		{"lockfile shown read-only as a version", "/repo/go.sum", false, "git:HEAD:go.sum", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := &lensDoc{path: c.path, buf: buffer.NewFromBytes([]byte(conflicted), buffer.Options{}), binary: c.binary, virtual: c.virtual}
			d.buf.SetReadOnly(true)
			err := replaceResolving(d, 0, 4, []string{"mine"})
			if c.edits {
				if err != nil || d.buf.Text() != "mine\n" || !d.buf.ReadOnly() {
					t.Fatalf("lockfile = %q, %v, read-only %v", d.buf.Text(), err, d.buf.ReadOnly())
				}
				return
			}
			if !errors.Is(err, errReadOnlyFile) || d.buf.Text() != conflicted || !d.buf.ReadOnly() {
				t.Fatalf("read-only file edited: %q, %v", d.buf.Text(), err)
			}
		})
	}
}
