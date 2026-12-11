package clipboard

import "testing"

func TestUJRemoteSessionsWithoutADisplayHaveNoSystemClipboard(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{"SSH_TTY": "/dev/pts/3"}, true},
		{map[string]string{"SSH_CONNECTION": "10.0.0.5 51234 10.0.0.9 22"}, true},
		{map[string]string{"SSH_TTY": "/dev/pts/1", "DISPLAY": "localhost:10.0"}, false},
		{map[string]string{"SSH_CONNECTION": "x", "WAYLAND_DISPLAY": "wayland-1"}, false},
		{map[string]string{"DISPLAY": ":0"}, false},
		{map[string]string{}, false},
	}
	for _, c := range cases {
		if got := remoteWithoutDisplay(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("remoteWithoutDisplay(%v) = %v, want %v", c.env, got, c.want)
		}
	}
}

func TestUJMemoryClipboardOwnsUpToTheFallback(t *testing.T) {
	c := NewMemory()
	_ = c.Write("deploy.sh")
	if !c.UsedFallback() {
		t.Fatal("a memory clipboard must report that it kept the text itself")
	}
	if got := mustRead(t, c); got != "deploy.sh" {
		t.Fatalf("read back %q", got)
	}
	works := NewWithBackend(&fake{})
	_ = works.Write("x")
	if works.UsedFallback() {
		t.Fatal("a working system clipboard is not a fallback")
	}
}
