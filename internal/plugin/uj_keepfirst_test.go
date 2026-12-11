package plugin

import (
	"errors"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
)

type keeper struct{ err error }

func (k keeper) KeepVersion(string, []byte, history.Reason) error { return k.err }

type doc struct{ buf *buffer.Buffer }

func (d doc) ID() int                               { return 1 }
func (d doc) Path() string                          { return "/n/Zoë.md" }
func (d doc) Name() string                          { return "Zoë.md" }
func (d doc) Untitled() bool                        { return false }
func (d doc) Modified() bool                        { return d.buf.Modified() }
func (d doc) Buffer() *buffer.Buffer                { return d.buf }
func (d doc) Markdown() *markdown.Cache             { return nil }
func (d doc) Apply(e []buffer.Edit) error           { return d.buf.ApplyEdits(e) }
func (d doc) ReplaceLines(int, int, []string) error { return nil }

func TestUJReplacingABufferRefusesOnlyUnsavedTextWithNoCopy(t *testing.T) {
	saved := doc{buffer.NewFromBytes([]byte("saved\n"), buffer.Options{})}
	edited := doc{buffer.NewFromBytes([]byte("saved\n"), buffer.Options{})}
	if err := edited.buf.ApplyEdits([]buffer.Edit{{Range: buffer.Range{Start: buffer.Pos{Line: 1}, End: buffer.Pos{Line: 1}}, Text: "unsaved"}}); err != nil {
		t.Fatal(err)
	}
	broken := keeper{errors.New("disk full")}
	for _, c := range []struct {
		k    keeper
		d    doc
		want Kept
	}{
		{keeper{}, edited, VersionKept},
		{keeper{}, saved, VersionKept},
		{broken, saved, VersionNotKept},
		{broken, edited, ReplaceRefused},
	} {
		if got := KeepBeforeReplacing(c.k, c.d, history.BeforeRestore); got != c.want {
			t.Errorf("keep err %v, modified %v: got %v, want %v", c.k.err, c.d.Modified(), got, c.want)
		}
	}
}
