package vaultfile

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func vault(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root, outside = filepath.Join(base, "vault"), filepath.Join(base, "elsewhere")
	for _, dir := range []string{root, outside, filepath.Join(root, "pics")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	write := func(path string, data []byte) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "pics", "ok.png"), buf.Bytes())
	write(filepath.Join(outside, "secret.png"), buf.Bytes())
	write(filepath.Join(outside, "id_ed25519"), []byte("-----BEGIN OPENSSH PRIVATE KEY-----"))
	write(filepath.Join(root, "notes.txt"), []byte("hello"))
	write(filepath.Join(root, "empty.png"), nil)
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	link(filepath.Join(outside, "id_ed25519"), "logo.png")
	link(filepath.Join(outside, "secret.png"), "away.png")
	link(filepath.Join(root, "pics", "ok.png"), "inside.png")
	link(outside, "assets")
	link(filepath.Join(outside, "talk.html"), "talk.html")
	return root, outside
}

func TestOnlyRealPicturesInsideTheVaultAreRead(t *testing.T) {
	root, outside := vault(t)
	for name, want := range map[string]error{
		filepath.Join(root, "pics", "ok.png"):                              nil,
		filepath.Join(root, "inside.png"):                                  nil,
		filepath.Join(root, "logo.png"):                                    ErrOutside,
		filepath.Join(root, "away.png"):                                    ErrOutside,
		filepath.Join(root, "pics", "..", "..", "elsewhere", "secret.png"): ErrOutside,
		filepath.Join(outside, "secret.png"):                               ErrOutside,
		filepath.Join(root, "notes.txt"):                                   ErrNotPicture,
		filepath.Join(root, "empty.png"):                                   ErrNotPicture,
		"/proc/self/environ":                                               ErrOutside,
	} {
		data, mime, err := Picture(root, name, 1<<20)
		if !errors.Is(err, want) {
			t.Errorf("Picture(%s) error %v, want %v", name, err, want)
		}
		if want == nil && (len(data) == 0 || mime != "image/png") {
			t.Errorf("Picture(%s) gave %d bytes of %q", name, len(data), mime)
		}
	}
	if _, _, err := Picture(root, filepath.Join(root, "pics", "ok.png"), 10); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a picture over the limit was read: %v", err)
	}
}

func TestWritesStayInsideTheVaultAndNeverFollowALink(t *testing.T) {
	root, outside := vault(t)
	for name, want := range map[string]error{
		filepath.Join(root, "deck.html"):                 nil,
		filepath.Join(root, "new", "dir", "deck.html"):   nil,
		filepath.Join(root, "talk.html"):                 ErrSymlink,
		filepath.Join(root, "assets", "copy.png"):        ErrOutside,
		filepath.Join(outside, "deck.html"):              ErrOutside,
		filepath.Join(root, "..", "elsewhere", "x.html"): ErrOutside,
	} {
		if err := Target(root, name); !errors.Is(err, want) {
			t.Errorf("Target(%s) = %v, want %v", name, err, want)
		}
	}
	if !IsLink(filepath.Join(root, "talk.html")) || IsLink(filepath.Join(root, "notes.txt")) {
		t.Error("IsLink does not tell a link from a file")
	}
}
