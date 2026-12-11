package git

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/ignore"
)

type diskFS struct{}

func (diskFS) ReadFile(p string) ([]byte, error)       { return os.ReadFile(p) }
func (diskFS) WriteFile(p string, d []byte) error      { return os.WriteFile(p, d, 0o600) }
func (diskFS) Stat(p string) (fs.FileInfo, error)      { return os.Stat(p) }
func (diskFS) MkdirAll(p string) error                 { return os.MkdirAll(p, 0o755) }
func (diskFS) ReadDir(p string) ([]fs.FileInfo, error) { return nil, nil }
func (diskFS) Walk(root string, fn func(string, fs.FileInfo) error) error {
	return filepath.Walk(root, func(p string, info fs.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		return fn(p, info)
	})
}

func writeAll(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func readOr(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "<missing>"
	}
	return string(data)
}

func TestUJBackupKeepsEveryTextFileAndNamesTheRest(t *testing.T) {
	root := t.TempDir()
	writeAll(t, root, map[string]string{
		"recetas.md":         "# Pan\n",
		"precios.txt":        "pan 25\n",
		"ventas/enero.csv":   "dia,total\n1,300\n",
		"Planung.org":        "* Kapitel\n",
		"messwerte.tsv":      "a\tb\n",
		"foto.png":           "png",
		"archivo.zip":        "PK\x03\x04\x00\x00binary",
		"manual.pdf":         "%PDF-1.4\n",
		".obsidian/app.json": "{}",
		".DS_Store":          "\x00\x00",
		"mdo.log":            "log\n",
		"exports/a.html":     "<p>a</p>\n",
	})
	f := backupFilter{skip: ignore.Globs([]string{"*.pdf", "exports/"}), text: textFiles(root, diskFS{})}
	c := countBackup(root, f)
	if c.notes != 1 || c.pictures != 1 || c.texts != 4 {
		t.Fatalf("counted %d notes, %d pictures, %d text files; want 1, 1, 4", c.notes, c.pictures, c.texts)
	}
	slices.Sort(c.left)
	if strings.Join(c.left, " ") != "archivo.zip manual.pdf" {
		t.Fatalf("left out %v, want the zip and the pdf", c.left)
	}
	for rel, want := range map[string]bool{"precios.txt": true, "ventas/enero.csv": true, "archivo.zip": false, "manual.pdf": false, ".DS_Store": false} {
		if got := f.keeps(rel); got != want {
			t.Errorf("keeps(%q) = %v, want %v", rel, got, want)
		}
	}
	got := leftOutNames([]string{"a.zip", "b.bin", "c.exe", "d.iso", "e.dmg", "f.7z"})
	if got != " Left out: a.zip, b.bin, c.exe, d.iso and 2 more." {
		t.Fatalf("leftOutNames = %q", got)
	}
}

func TestUJCopyToFolderCopiesAndNeverOverwritesChangesMadeThere(t *testing.T) {
	root, dest := t.TempDir(), filepath.Join(t.TempDir(), "Recetas")
	writeAll(t, root, map[string]string{
		"pan.md":        "# Pan\n",
		"precios.txt":   "pan 25\n",
		"fotos/pan.png": "png",
		".git/config":   "[core]\n",
		"exports/a.pdf": "%PDF",
		"tool.bin":      "\x00\x01",
	})
	f := backupFilter{skip: ignore.Globs([]string{"exports/"}), text: textFiles(root, diskFS{})}
	records, report, err := copyToFolder(diskFS{}, root, dest, f, copyRecords{})
	if err != nil || report.copied != 3 || len(report.keptAlone) != 0 {
		t.Fatalf("first copy: %+v, %v", report, err)
	}
	for rel, want := range map[string]string{"pan.md": "# Pan\n", "precios.txt": "pan 25\n", "fotos/pan.png": "png", ".git/config": "<missing>", "exports/a.pdf": "<missing>", "tool.bin": "<missing>"} {
		if got := readOr(filepath.Join(dest, rel)); got != want {
			t.Errorf("%s in the copy = %q, want %q", rel, got, want)
		}
	}
	records = readCopyRecords(diskFS{}, writeRecords(t, records))
	writeAll(t, root, map[string]string{"pan.md": "# Pan\n\nMás harina.\n", "precios.txt": "pan 30\n"})
	writeAll(t, dest, map[string]string{"precios.txt": "pan 28 (edited on the phone)\n"})
	records, report, err = copyToFolder(diskFS{}, root, dest, f, records)
	if err != nil || report.copied != 1 || strings.Join(report.keptAlone, " ") != "precios.txt" {
		t.Fatalf("second copy: %+v, %v", report, err)
	}
	if got := readOr(filepath.Join(dest, "pan.md")); got != "# Pan\n\nMás harina.\n" {
		t.Fatalf("a saved change was not copied: %q", got)
	}
	if got := readOr(filepath.Join(dest, "precios.txt")); got != "pan 28 (edited on the phone)\n" {
		t.Fatalf("a change made in the copy was overwritten: %q", got)
	}
	os.Remove(filepath.Join(root, "pan.md"))
	if _, _, err := copyToFolder(diskFS{}, root, dest, f, records); err != nil {
		t.Fatal(err)
	}
	if readOr(filepath.Join(dest, "pan.md")) == "<missing>" {
		t.Fatal("a note deleted here was removed from the copy")
	}
}

func TestUJCopyToFolderLeavesUnknownFilesThereAlone(t *testing.T) {
	root, dest := t.TempDir(), t.TempDir()
	writeAll(t, root, map[string]string{"a.md": "mine\n", "b.md": "same\n"})
	writeAll(t, dest, map[string]string{"a.md": "someone else's\n", "b.md": "same\n"})
	f := backupFilter{text: textFiles(root, diskFS{})}
	_, report, err := copyToFolder(diskFS{}, root, dest, f, copyRecords{})
	if err != nil || report.copied != 0 || report.same != 1 || strings.Join(report.keptAlone, " ") != "a.md" {
		t.Fatalf("copy into a folder with other files: %+v, %v", report, err)
	}
	if got := readOr(filepath.Join(dest, "a.md")); got != "someone else's\n" {
		t.Fatalf("an unknown file was overwritten: %q", got)
	}
}

func writeRecords(t *testing.T, rs copyRecords) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "records")
	if err := os.WriteFile(file, []byte(rs.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}
