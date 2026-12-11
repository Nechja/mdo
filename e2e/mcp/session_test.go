package mcp_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func onDisk(t *testing.T, vault, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(vault, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func wantDisk(t *testing.T, vault, rel, want string) {
	t.Helper()
	if got := onDisk(t, vault, rel); got != want {
		t.Fatalf("%s on disk:\n got %q\nwant %q", rel, got, want)
	}
}

func sha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

type noteRead struct {
	Path        string `json:"path"`
	Text        string `json:"text"`
	ContentHash string `json:"content_hash"`
}

type writeResult struct {
	Path        string `json:"path"`
	ContentHash string `json:"content_hash"`
	Line        int    `json:"line"`
}

func TestAgentSessionWithWrites(t *testing.T) {
	garden := "# Garden\n\nPlant the tomatoes after the frost.\n- [ ] buy seed trays\n- [ ] mend the fence\n"
	ideas := "# Ideas\n\nSee [[garden]] and [the plan](projects/garden.md#garden).\n"
	template := "# {{date:YYYY-MM-DD}}\n\n## Tasks\n\n## Log\n"
	vault := notesVault(t, map[string]string{
		"projects/garden.md": garden,
		"ideas.md":           ideas,
		"inbox.md":           "# Inbox\n\nCall the plumber.\n",
		"templates/day.md":   template,
	})
	home, env := sandbox(t)
	configFile := filepath.Join(home, ".config", "mdoffice", "config.toml")
	config := "[plugins.daily]\nfolder = \"journal\"\nformat = \"YYYY-MM-DD\"\ntemplate = \"templates/day\"\n"
	if err := os.MkdirAll(filepath.Dir(configFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	c := launchIn(t, home, env, "--write", vault)
	c.initialize()
	names := c.toolNames()
	for _, want := range []string{"search_notes", "read_note", "add_task", "set_task", "rename_note", "replace_in_note", "restore_version", "note_history"} {
		if !slices.Contains(names, want) {
			t.Fatalf("tools/list lacks %s: %v", want, names)
		}
	}

	var found struct {
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	structured(t, c.call("search_notes", map[string]any{"query": "tomatoes"}), &found)
	if len(found.Results) != 1 || found.Results[0].Path != "projects/garden.md" {
		t.Fatalf("search %+v", found.Results)
	}
	var first noteRead
	structured(t, c.call("read_note", map[string]any{"path": "projects/garden.md"}), &first)
	if first.Text != garden || first.ContentHash != sha(garden) {
		t.Fatalf("read_note %+v", first)
	}

	before := time.Now().Format("2006-01-02")
	var added writeResult
	structured(t, c.call("add_task", map[string]any{"text": "water the seedlings", "heading": "Tasks"}), &added)
	after := time.Now().Format("2006-01-02")
	day := before
	if added.Path != "journal/"+before+".md" {
		day = after
	}
	daily := "journal/" + day + ".md"
	if added.Path != daily {
		t.Fatalf("add_task wrote %s, want %s", added.Path, daily)
	}
	todayNote := "# " + day + "\n\n## Tasks\n- [ ] water the seedlings\n\n## Log\n"
	wantDisk(t, vault, daily, todayNote)
	if added.ContentHash != sha(todayNote) {
		t.Fatalf("add_task hash %s", added.ContentHash)
	}
	wantDisk(t, vault, "templates/day.md", template)

	var checked writeResult
	structured(t, c.call("set_task", map[string]any{"path": "projects/garden.md", "line": 4, "done": true, "text": "buy seed trays"}), &checked)
	gardenChecked := "# Garden\n\nPlant the tomatoes after the frost.\n- [x] buy seed trays\n- [ ] mend the fence\n"
	wantDisk(t, vault, "projects/garden.md", gardenChecked)

	var moved struct {
		Path         string   `json:"path"`
		OldPath      string   `json:"old_path"`
		UpdatedFiles []string `json:"updated_files"`
		UpdatedLinks int      `json:"updated_links"`
	}
	structured(t, c.call("rename_note", map[string]any{"path": "projects/garden.md", "new_path": "projects/vegetables.md"}), &moved)
	if moved.Path != "projects/vegetables.md" || moved.OldPath != "projects/garden.md" || !slices.Equal(moved.UpdatedFiles, []string{"ideas.md"}) || moved.UpdatedLinks != 2 {
		t.Fatalf("rename %+v", moved)
	}
	if _, err := os.Stat(filepath.Join(vault, "projects", "garden.md")); err == nil {
		t.Fatal("the old name is still on disk")
	}
	wantDisk(t, vault, "projects/vegetables.md", gardenChecked)
	wantDisk(t, vault, "ideas.md", "# Ideas\n\nSee [[vegetables]] and [the plan](projects/vegetables.md#garden).\n")

	stale := c.call("replace_in_note", map[string]any{"path": "projects/vegetables.md", "old_text": "tomatoes", "new_text": "peppers", "expected_hash": first.ContentHash})
	if !stale.IsError || !strings.Contains(stale.text(), "changed since it was read") {
		t.Fatalf("a stale hash was not refused: %s", stale.text())
	}
	wantDisk(t, vault, "projects/vegetables.md", gardenChecked)

	var current noteRead
	structured(t, c.call("read_note", map[string]any{"path": "projects/vegetables.md"}), &current)
	if current.ContentHash != sha(gardenChecked) {
		t.Fatalf("hash after rename %s", current.ContentHash)
	}
	var replaced writeResult
	structured(t, c.call("replace_in_note", map[string]any{"path": "projects/vegetables.md", "old_text": "tomatoes", "new_text": "peppers", "expected_hash": current.ContentHash}), &replaced)
	gardenReplaced := strings.Replace(gardenChecked, "tomatoes", "peppers", 1)
	wantDisk(t, vault, "projects/vegetables.md", gardenReplaced)
	if replaced.Line != 3 || replaced.ContentHash != sha(gardenReplaced) {
		t.Fatalf("replace %+v", replaced)
	}

	var history struct {
		Versions []struct {
			ID string `json:"id"`
		} `json:"versions"`
	}
	structured(t, c.call("note_history", map[string]any{"path": "projects/vegetables.md"}), &history)
	restoreID := ""
	for _, v := range history.Versions {
		var version struct {
			Version struct {
				Text string `json:"text"`
			} `json:"version"`
		}
		structured(t, c.call("note_history", map[string]any{"path": "projects/vegetables.md", "version_id": v.ID}), &version)
		if version.Version.Text == gardenChecked && restoreID == "" {
			restoreID = v.ID
		}
	}
	if restoreID == "" {
		t.Fatalf("Local History lacks the text before the replace: %+v", history.Versions)
	}
	var restored writeResult
	structured(t, c.call("restore_version", map[string]any{"path": "projects/vegetables.md", "version_id": restoreID, "expected_hash": replaced.ContentHash}), &restored)
	wantDisk(t, vault, "projects/vegetables.md", gardenChecked)
	if restored.ContentHash != sha(gardenChecked) {
		t.Fatalf("restore hash %s", restored.ContentHash)
	}

	c.stdin.Close()
	if err := c.waitExit(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(configFile); string(got) != config {
		t.Fatalf("config.toml changed to %q", got)
	}
	filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err == nil && (d.Name() == "session.toml" || d.Name() == "mdo.log") {
			t.Errorf("mcp mode wrote %s", path)
		}
		return nil
	})
	if _, err := os.Stat(filepath.Join(vault, ".mdo")); err == nil {
		t.Error("mcp mode wrote folder settings into the vault")
	}
	wantDisk(t, vault, "inbox.md", "# Inbox\n\nCall the plumber.\n")
	wantDisk(t, vault, daily, todayNote)
}

func TestAllowCodeKeepsDailyNotesOutOfTheRepo(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/tool\n", "main.go": "package main\n", "NOTES.md": "# Notes\n"}
	t.Run("no notes folder", func(t *testing.T) {
		home, env := sandbox(t)
		repo := notesVault(t, files)
		c := launchIn(t, home, env, "--allow-code", "--write", repo)
		c.initialize()
		if res := c.call("add_task", map[string]any{"text": "fix the build"}); !res.IsError || !strings.Contains(res.text(), "code project") {
			t.Fatalf("add_task in a code project: %s", res.text())
		}
		if res := c.call("daily_note", map[string]any{}); !res.IsError {
			t.Fatalf("daily_note in a code project: %s", res.text())
		}
		if _, err := os.Stat(filepath.Join(repo, "journal")); err == nil {
			t.Fatal("a journal folder appeared in the repo")
		}
	})
	t.Run("personal notes folder", func(t *testing.T) {
		home, env := sandbox(t)
		repo := notesVault(t, files)
		notes := t.TempDir()
		configFile := filepath.Join(home, ".config", "mdoffice", "config.toml")
		if err := os.MkdirAll(filepath.Dir(configFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(configFile, []byte("[vault]\nroot = \""+filepath.ToSlash(notes)+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		c := launchIn(t, home, env, "--allow-code", "--write", repo)
		c.initialize()
		res := c.call("add_task", map[string]any{"text": "fix the build"})
		if !res.IsError || !strings.Contains(res.text(), filepath.ToSlash(notes)) {
			t.Fatalf("add_task did not name the notes folder: %s", res.text())
		}
		if _, err := os.Stat(filepath.Join(repo, "journal")); err == nil {
			t.Fatal("a journal folder appeared in the repo")
		}
		if entries, _ := os.ReadDir(notes); len(entries) != 0 {
			t.Fatalf("wrote outside the served folder: %d entries", len(entries))
		}
		wantDisk(t, repo, "NOTES.md", "# Notes\n")
	})
}
