package git_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func listsRow(rows []string, label string) bool {
	return slices.ContainsFunc(rows, func(row string) bool { return strings.HasSuffix(strings.TrimSpace(row), label) })
}

func TestUJBackupKeepsTheBakerysTextFiles(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("recetas.md", "# Recetas\n")
	s.write("precios.txt", "pan 25\n")
	s.write("ventas/diciembre.csv", "dia,total\n9,1200\n")
	s.write("fotos/concha.png", "png\n")
	s.write("catalogo.zip", "PK\x03\x04\x00\x00\x00")
	tm := s.open("recetas.md", harness.Launch{Env: []string{"LC_ALL=es_MX.UTF-8"}, Cols: 140})
	tm.WaitFor("# Recetas")
	runPalette(tm, "Backup: Set Up Backup")
	scr := tm.WaitFor("1 note, 1 picture, 2 other text files in")
	if !scr.Contains("Left out: catalogo.zip") {
		t.Fatalf("the dialog does not name the file it leaves out:\n%s", scr.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Backup is set up", 20*time.Second)
	files := strings.Fields(s.git("ls-files"))
	for _, want := range []string{"precios.txt", "ventas/diciembre.csv", "recetas.md", "fotos/concha.png"} {
		if !slices.Contains(files, want) {
			t.Errorf("backup left out %s: %v", want, files)
		}
	}
	if slices.Contains(files, "catalogo.zip") {
		t.Errorf("backup took a file it said it leaves out: %v", files)
	}
}

func TestUJSetUpBackupAnswersCloudWordsInSeveralLanguages(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("memo.md", "# Memo\n")
	tm := s.open("memo.md", harness.Launch{Cols: 140})
	tm.WaitFor("# Memo")
	for _, word := range []string{"nube", "cloud", "respaldo", "copia de seguridad", "Sicherung", "Datensicherung", "sauvegarde"} {
		rows := paletteRows(t, tm, word)
		if !listsRow(rows, "Backup: Set Up Backup…") {
			t.Errorf("%q does not list Set Up Backup: %q", word, rows)
		}
	}
	for _, word := range []string{"nube", "dropbox", "onedrive", "drive"} {
		if rows := paletteRows(t, tm, word); !listsRow(rows, "Backup: Copy to a Folder…") {
			t.Errorf("%q does not list Copy to a Folder: %q", word, rows)
		}
	}
}

func TestUJCopyToAFolderKeepsASyncFolderUpToDate(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("recetas.md", "# Recetas\n")
	s.write("precios.txt", "pan 25\n")
	s.write(".obsidian/app.json", "{}\n")
	drive := filepath.Join(s.root, "Google Drive")
	if err := os.MkdirAll(drive, 0o755); err != nil {
		t.Fatal(err)
	}
	copyOf := func(name string) string {
		data, err := os.ReadFile(filepath.Join(drive, "repo", name))
		if err != nil {
			return ""
		}
		return string(data)
	}
	tm := s.open("recetas.md", harness.Launch{Home: s.root, Cols: 140})
	tm.WaitFor("# Recetas")
	runPalette(tm, "Backup: Copy to a Folder")
	tm.WaitFor("Google Drive, Dropbox or OneDrive")
	tm.Type(filepath.Join(s.root, "Nowhere"))
	tm.WaitFor("There is no folder")
	for range len(filepath.Join(s.root, "Nowhere")) {
		tm.Press("backspace")
	}
	tm.Type("~/Google Drive")
	tm.Press("enter")
	tm.WaitFor("Your notes are copied to ~/Google Drive/repo")
	if copyOf("recetas.md") != "# Recetas\n" || copyOf("precios.txt") != "pan 25\n" {
		t.Fatalf("the copy is missing notes: %q %q", copyOf("recetas.md"), copyOf("precios.txt"))
	}
	if _, err := os.Stat(filepath.Join(drive, "repo", ".obsidian")); err == nil {
		t.Fatal("hidden folders were copied")
	}
	if _, err := os.Stat(filepath.Join(s.dir, ".git")); err == nil {
		t.Fatal("copying to a folder set up git")
	}
	tm.Press("ctrl+end")
	tm.Type("Conchas")
	tm.Press("ctrl+s")
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(copyOf("recetas.md"), "Conchas"); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the saved change did not reach the copy: %q", copyOf("recetas.md"))
		}
	}
	harness.WriteFile(t, filepath.Join(drive, "repo", "recetas.md"), "# Recetas\n\nEdited on the phone.\n")
	tm.Type(" y bolillos")
	tm.Press("ctrl+s")
	tm.WaitFor("Not copied over: recetas.md", 20*time.Second)
	if got := copyOf("recetas.md"); got != "# Recetas\n\nEdited on the phone.\n" {
		t.Fatalf("a change made in the sync folder was overwritten: %q", got)
	}
	if !strings.Contains(s.read("recetas.md"), "y bolillos") {
		t.Fatalf("the note itself lost the edit: %q", s.read("recetas.md"))
	}
	if runtime.GOOS != "windows" {
		privateCopyRecords(t, s.root, drive)
	}
}

func privateCopyRecords(t *testing.T, home, drive string) {
	t.Helper()
	found := 0
	_ = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil || strings.HasPrefix(p, drive) {
			return nil
		}
		inRecords := strings.Contains(p, string(filepath.Separator)+"copy-folders.d")
		if d.Name() != "copy-folders" && !inRecords {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		found++
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s is %v, want %v", p, info.Mode().Perm(), want)
		}
		return nil
	})
	if found < 2 {
		t.Fatalf("copy records not found under %s (%d)", home, found)
	}
}
