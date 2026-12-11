package e2e

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

const (
	updatesBuild   = "0.1.0-20261201.abc1234"
	updatesNewer   = "0.1.0-20261210.def5678"
	updatesMarker  = ".mdo-installed-by-script"
	updatesPayload = "#!/bin/sh\necho the newer mdo\n"
	updatesSource  = "MDO_UPDATE_TEST_SOURCE"
	updatesNotice  = "↑ update"
	updatesAsk     = "Check for updates daily?"
	updatesWait    = 20 * time.Second
)

var releaseBuild = sync.OnceValues(func() (string, error) {
	root, err := filepath.Abs("..")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("mdo-e2e-%d", os.Getuid()), "release")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "mdo")
	cmd := exec.Command("go", "build", "-ldflags", "-X mdoffice/cmd/mdo/launch.Version="+updatesBuild, "-o", out+".tmp", "./cmd/mdo")
	cmd.Dir = root
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%v\n%s", err, msg)
	}
	return out, os.Rename(out+".tmp", out)
})

func installedCopy(t *testing.T, marker bool) string {
	t.Helper()
	built, err := releaseBuild()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(built)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "mdo")
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	if marker {
		writeFile(t, filepath.Join(dir, updatesMarker), "")
	}
	return exe
}

type updateSite struct {
	*httptest.Server
	mu    sync.Mutex
	paths []string
}

func newUpdateSite(t *testing.T, latest string) *updateSite {
	t.Helper()
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	w.Write([]byte(updatesPayload))
	w.Close()
	name := "mdo-" + runtime.GOOS + "-" + runtime.GOARCH + ".gz"
	sum := sha256.Sum256(packed.Bytes())
	commit := strings.Repeat(latest[len(latest)-7:], 6)[:40]
	files := map[string][]byte{
		"/latest.json": fmt.Appendf(nil, `{"version":%q,"commit":%q,"builtAt":"2026-12-10T08:00:00Z"}`, latest, commit),
		"/SHA256SUMS":  []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n"),
		"/" + name:     packed.Bytes(),
	}
	s := &updateSite{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.paths = append(s.paths, r.URL.Path)
		s.mu.Unlock()
		data, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *updateSite) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.paths...)
}

func (s *updateSite) env() []string { return []string{updatesSource + "=" + s.URL} }

func updatesStatusHas(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("status bar has "+text, func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), text)
	}, updatesWait)
}

func programAt(t *testing.T, exe string) string {
	t.Helper()
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestUpdatesDevBuildExplainsFromTheHelpMenu(t *testing.T) {
	t.Parallel()
	site := newUpdateSite(t, updatesNewer)
	tm := start(t, launch{args: []string{"README.md"}, env: site.env(), cols: 120})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("alt+h")
	menuTitleOpen(t, tm, "Help")
	tm.WaitFor("Check for Updates…")
	tm.ClickText("Check for Updates…")
	tm.WaitFor("Development build.")
	tm.WaitFor("mdo.nechja.io for updates.")
	tm.Press("enter")
	tm.WaitGone("Development build")
	if asked := site.asked(); len(asked) != 0 {
		t.Fatalf("a development build asked the update site for %q", asked)
	}
	quit(t, tm)
}

func TestUpdatesOptInShowsTheNoticeAndUpdateNowReplacesTheCopy(t *testing.T) {
	t.Parallel()
	site := newUpdateSite(t, updatesNewer)
	exe := installedCopy(t, true)
	original := programAt(t, exe)
	home := t.TempDir()
	tm := start(t, launch{bin: exe, home: home, args: []string{"README.md"}, env: site.env(), cols: 120})
	tm.WaitFor("Markdown Office sample vault")
	config := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))

	runFromPalette(tm, "check for updates", "Help: Check for Updates…")
	tm.WaitFor(updatesAsk)
	if len(site.asked()) != 0 {
		t.Fatal("the site was asked before the question was answered")
	}
	tm.Press("enter")
	tm.WaitFor("available (current: "+updatesBuild, updatesWait)
	tm.WaitFor(updatesNewer)
	tm.WaitFor("Update Now")
	tm.Press("tab", "enter")
	tm.WaitGone("Update Now")
	updatesStatusHas(tm, updatesNotice)

	saved := chromeWaitConfig(t, tm, "check_automatically = true")
	if !strings.Contains(config, "reduced_motion = true") || !strings.Contains(saved, "reduced_motion = true") {
		t.Fatalf("saying Yes lost the settings already there:\n%s", saved)
	}
	waitSessionHolds(t, tm, home, "auto_check_asked", "last_check", updatesNewer)
	if session := sessionText(home); strings.Contains(session, "check_automatically") {
		t.Fatalf("the preference went to session.toml:\n%s", session)
	}
	if programAt(t, exe) != original {
		t.Fatal("Not Now changed the program")
	}

	tm.ClickText(updatesNotice)
	tm.WaitFor("Update Now")
	tm.Press("enter")
	tm.WaitFor("Restart MDO to finish", updatesWait)
	if got := programAt(t, exe); got != updatesPayload {
		t.Fatalf("Update Now did not replace the copy: %d bytes", len(got))
	}
	info, err := os.Stat(exe)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("the new program is not executable: %v %v", info.Mode(), err)
	}
	entries, _ := os.ReadDir(filepath.Dir(exe))
	if len(entries) != 2 {
		t.Fatalf("the update left files behind: %v", entries)
	}
	tm.Press("enter")
	tm.WaitGone("Restart MDO")
	tm.WaitForFunc("the notice is gone", func(s *rig.Screen) bool {
		_, rows := s.Size()
		return !strings.Contains(s.Line(rows-1), updatesNotice)
	})
	quit(t, tm)
}

func TestUpdatesWithoutTheMarkerOfferTheCommandAndReplaceNothing(t *testing.T) {
	t.Parallel()
	site := newUpdateSite(t, updatesNewer)
	exe := installedCopy(t, false)
	original := programAt(t, exe)
	home := t.TempDir()
	tm := start(t, launch{bin: exe, home: home, args: []string{"README.md"}, env: site.env(), cols: 140})
	tm.WaitFor("Markdown Office sample vault")
	config := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))

	runFromPalette(tm, "update", "Help: Check for Updates…")
	tm.WaitFor(updatesAsk)
	tm.Press("tab", "enter")
	tm.WaitFor("curl -fsSL https://mdo.nechja.io/install.sh | sh", updatesWait)
	tm.WaitFor("Copy")
	tm.Press("enter")
	tm.ExpectClipboard("curl -fsSL https://mdo.nechja.io/install.sh | sh")
	waitSessionHolds(t, tm, home, "auto_check_asked")
	quit(t, tm)

	if programAt(t, exe) != original {
		t.Fatal("a copy without the marker was replaced")
	}
	for _, path := range site.asked() {
		if path != "/latest.json" {
			t.Fatalf("a copy that can't be updated downloaded %s", path)
		}
	}
	configUnchanged(t, filepath.Join(home, ".config", "mdo", "config.toml"), config, "answering Not Now")
	if updatesNoticeShown(t, exe, home, site) {
		t.Fatal("the notice showed without opting in")
	}
}

func updatesNoticeShown(t *testing.T, exe, home string, site *updateSite) bool {
	t.Helper()
	tm := start(t, launch{bin: exe, home: home, args: []string{"README.md"}, env: site.env(), cols: 140})
	tm.WaitFor("Markdown Office sample vault")
	before := len(site.asked())
	deadline := time.Now().Add(6 * time.Second)
	shown := false
	for time.Now().Before(deadline) && !shown {
		scr := tm.WaitStable(200*time.Millisecond, time.Second)
		_, rows := scr.Size()
		shown = strings.Contains(scr.Line(rows-1), updatesNotice)
	}
	if after := len(site.asked()); after != before {
		t.Fatalf("an automatic check ran without opting in: %q", site.asked())
	}
	quit(t, tm)
	return shown
}

func TestUpdatesDailyCheckAfterOptInShowsTheNoticeQuietly(t *testing.T) {
	t.Parallel()
	site := newUpdateSite(t, updatesNewer)
	exe := installedCopy(t, true)
	home := t.TempDir()
	config := "[plugins.updates]\nenabled = true\ncheck_automatically = true\n"
	tm := start(t, launch{bin: exe, home: home, config: config, args: []string{"README.md"}, env: site.env(), cols: 120})
	tm.WaitFor("Markdown Office sample vault")
	configPath := filepath.Join(home, ".config", "mdo", "config.toml")
	written := readFile(t, configPath)
	updatesStatusHas(tm, updatesNotice)
	if scr := tm.Screen(); scr.Contains("Update Available") || scr.Contains(updatesAsk) {
		t.Fatal("the daily check opened a dialog")
	}
	waitSessionHolds(t, tm, home, "last_check", updatesNewer)
	quit(t, tm)
	configUnchanged(t, configPath, written, "the daily check")
	if n := len(site.asked()); n != 1 {
		t.Fatalf("the daily check asked %d times: %q", n, site.asked())
	}

	again := start(t, launch{bin: exe, home: home, args: []string{"README.md"}, env: site.env(), cols: 120})
	again.WaitFor("Markdown Office sample vault")
	updatesStatusHas(again, updatesNotice)
	again.WaitStable(500*time.Millisecond, 8*time.Second)
	time.Sleep(4 * time.Second)
	if n := len(site.asked()); n != 1 {
		t.Fatalf("a restart within the day checked again: %q", site.asked())
	}
	quit(t, again)
	if programAt(t, exe) == updatesPayload {
		t.Fatal("the daily check installed the update by itself")
	}
}
