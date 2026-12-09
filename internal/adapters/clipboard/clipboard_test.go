package clipboard

import (
	"errors"
	"testing"
)

type fake struct {
	text      string
	readDown  bool
	writeDown bool
}

func (f *fake) ReadAll() (string, error) {
	if f.readDown {
		return "", errors.New("no clipboard utilities available")
	}
	return f.text, nil
}

func (f *fake) WriteAll(text string) error {
	if f.writeDown {
		return errors.New("no clipboard utilities available")
	}
	f.text = text
	return nil
}

func mustRead(t *testing.T, c *Clipboard) string {
	t.Helper()
	got, err := c.Read()
	if err != nil {
		t.Fatalf("Read must never fail: %v", err)
	}
	return got
}

func TestRoundTripWithoutSystemClipboard(t *testing.T) {
	for name, c := range map[string]*Clipboard{
		"no backend":     NewMemory(),
		"broken backend": NewWithBackend(&fake{readDown: true, writeDown: true}),
	} {
		if got := mustRead(t, c); got != "" {
			t.Errorf("%s: fresh clipboard = %q", name, got)
		}
		text := "héllo\n\twörld 🏳️‍⚧️"
		if err := c.Write(text); err != nil {
			t.Errorf("%s: Write must never fail: %v", name, err)
		}
		if got := mustRead(t, c); got != text {
			t.Errorf("%s: got %q, want %q", name, got, text)
		}
		if !c.UsedFallback() {
			t.Errorf("%s: UsedFallback should report the in-process path", name)
		}
	}
}

func TestSystemClipboardIsPreferredWhenHealthy(t *testing.T) {
	f := &fake{}
	c := NewWithBackend(f)
	c.Write("from mdo")
	if f.text != "from mdo" || c.UsedFallback() {
		t.Errorf("write did not reach the system clipboard: %q", f.text)
	}
	f.text = "from the browser"
	if got := mustRead(t, c); got != "from the browser" {
		t.Errorf("text copied elsewhere is not pasteable: %q", got)
	}
}

func TestFailedWriteIsNotShadowedByOldSystemContent(t *testing.T) {
	f := &fake{text: "old system content"}
	c := NewWithBackend(f)
	f.writeDown = true
	c.Write("fresh copy")

	if got := mustRead(t, c); got != "fresh copy" {
		t.Errorf("got %q, want the text just copied", got)
	}
	f.writeDown = false
	c.Write("second copy")
	f.text = "external again"
	if got := mustRead(t, c); got != "external again" {
		t.Errorf("after recovery the system clipboard should win again, got %q", got)
	}
}

func TestReadFailureOrEmptyFallsBackToLastKnownText(t *testing.T) {
	f := &fake{}
	c := NewWithBackend(f)
	c.Write("kept")
	f.text = ""
	if got := mustRead(t, c); got != "kept" {
		t.Errorf("empty system clipboard: got %q", got)
	}
	f.text = "seen once"
	mustRead(t, c)
	f.readDown = true
	if got := mustRead(t, c); got != "seen once" {
		t.Errorf("system read failure: got %q, want the last text seen", got)
	}
}
