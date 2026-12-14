package updates

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"mdoffice/internal/ports"
)

const (
	testVersion = "0.1.0-20261201.abc1234"
	oldProgram  = "old program bytes"
	newProgram  = "new program bytes, a little longer"
	packedName  = "mdo-linux-amd64.gz"
)

type site struct {
	*httptest.Server
	mu       sync.Mutex
	files    map[string][]byte
	asked    []string
	agents   []string
	extras   []string
	handlers map[string]http.HandlerFunc
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{files: map[string][]byte{}, handlers: map[string]http.HandlerFunc{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.URL.Path)
		s.agents = append(s.agents, r.UserAgent())
		if r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			s.extras = append(s.extras, r.URL.String())
		}
		handler, custom := s.handlers[r.URL.Path]
		data, ok := s.files[strings.TrimPrefix(r.URL.Path, "/")]
		s.mu.Unlock()
		if custom {
			handler(w, r)
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *site) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

func gz(t *testing.T, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sumOf(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func (s *site) publish(t *testing.T, program []byte) {
	t.Helper()
	packed := gz(t, program)
	s.files[packedName] = packed
	s.files["SHA256SUMS"] = []byte(sumOf([]byte("other")) + "  mdo-darwin-arm64.gz\n" + sumOf(packed) + "  " + packedName + "\n")
	s.files["latest.json"] = []byte(`{"version":"0.1.0-20261210.def5678","commit":"def5678aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","builtAt":"2026-12-10T08:00:00Z"}`)
}

type installed struct {
	dir string
	exe string
}

func installAt(t *testing.T, marker bool) installed {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "mdo")
	if err := os.WriteFile(exe, []byte(oldProgram), 0o755); err != nil {
		t.Fatal(err)
	}
	if marker {
		if err := os.WriteFile(filepath.Join(dir, Marker), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return installed{dir: dir, exe: exe}
}

func (i installed) port(s *site, adjust ...func(*Options)) *Port {
	o := Options{Source: s.URL, Version: testVersion, GOOS: "linux", GOARCH: "amd64", Executable: func() (string, error) { return i.exe, nil }}
	for _, a := range adjust {
		a(&o)
	}
	return New(o)
}

func (i installed) untouched(t *testing.T, wantNames ...string) {
	t.Helper()
	data, err := os.ReadFile(i.exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != oldProgram {
		t.Fatalf("the installed program changed: %q", data)
	}
	i.holds(t, wantNames...)
}

func (i installed) holds(t *testing.T, wantNames ...string) {
	t.Helper()
	entries, err := os.ReadDir(i.dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	slices.Sort(wantNames)
	if !slices.Equal(names, wantNames) {
		t.Fatalf("folder holds %q, want %q", names, wantNames)
	}
}

func TestLatestReadsTheReleaseNoticeWithAPlainRequest(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	r, err := installAt(t, true).port(s).Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := ports.Release{Version: "0.1.0-20261210.def5678", Commit: "def5678aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", BuiltAt: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}
	if r.Version != want.Version || r.Commit != want.Commit || !r.BuiltAt.Equal(want.BuiltAt) {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	if !slices.Equal(s.agents, []string{"mdo/" + testVersion}) || len(s.extras) != 0 || !slices.Equal(s.requests(), []string{"/latest.json"}) {
		t.Fatalf("the request carried more than a plain GET: agents %q, extras %q, paths %q", s.agents, s.extras, s.requests())
	}
}

func TestLatestFailsQuietlyWhenOfflineOrSlow(t *testing.T) {
	gone := newSite(t)
	gone.Close()
	if _, err := installAt(t, true).port(gone).Latest(context.Background()); !errors.Is(err, ErrOffline) {
		t.Fatalf("an unreachable site gave %v", err)
	}
	slow := newSite(t)
	release := make(chan struct{})
	defer close(release)
	slow.handlers["/latest.json"] = func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := installAt(t, true).port(slow).Latest(ctx); !errors.Is(err, ErrOffline) {
		t.Fatalf("a site that never answers gave %v", err)
	}
	if waited := time.Since(began); waited > 5*time.Second {
		t.Fatalf("the timeout was not kept: %v", waited)
	}
	broken := newSite(t)
	broken.files["latest.json"] = []byte("<html>not json</html>")
	if _, err := installAt(t, true).port(broken).Latest(context.Background()); err == nil {
		t.Fatal("a garbled release notice was accepted")
	}
}

func TestInstallReplacesTheProgramAndLeavesNoTemporaryFiles(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	at := installAt(t, true)
	p := at.port(s)
	if plan := p.Plan(); plan.Route != ports.UpdateInPlace {
		t.Fatalf("a scripted install in a writable folder was not updated in place: %+v", plan)
	}
	if err := p.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(at.exe)
	if err != nil || string(data) != newProgram {
		t.Fatalf("the program was not replaced: %q %v", data, err)
	}
	info, err := os.Stat(at.exe)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o755) {
		t.Fatalf("the new program is not executable: %v %v", info.Mode(), err)
	}
	at.holds(t, "mdo", Marker)
}

func TestInstallFollowsALinkToTheRealProgram(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	at := installAt(t, true)
	links := t.TempDir()
	link := filepath.Join(links, "mdo")
	if err := os.Symlink(at.exe, link); err != nil {
		t.Skip(err)
	}
	p := at.port(s, func(o *Options) { o.Executable = func() (string, error) { return link, nil } })
	if err := p.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(at.exe); string(data) != newProgram {
		t.Fatalf("the linked program was not replaced: %q", data)
	}
	if target, err := os.Readlink(link); err != nil || target != at.exe {
		t.Fatalf("the link was replaced instead of the program: %q %v", target, err)
	}
}

func TestInstallRefusesABadChecksumAndKeepsTheOldProgram(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	s.files[packedName] = gz(t, []byte("tampered program"))
	at := installAt(t, true)
	if err := at.port(s).Install(context.Background()); !errors.Is(err, ErrChecksum) {
		t.Fatalf("a download that doesn't match SHA256SUMS gave %v", err)
	}
	at.untouched(t, "mdo", Marker)

	missing := newSite(t)
	missing.publish(t, []byte(newProgram))
	missing.files["SHA256SUMS"] = []byte(sumOf([]byte("x")) + "  mdo-windows-amd64.zip\n")
	if err := at.port(missing).Install(context.Background()); err == nil {
		t.Fatal("a build missing from SHA256SUMS was installed")
	}
	at.untouched(t, "mdo", Marker)
	if slices.Contains(missing.requests(), "/"+packedName) {
		t.Fatal("a build with no published checksum was downloaded")
	}
}

func TestInstallRefusesOversizedDownloads(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 1<<20)
	cases := map[string]func(*Options){
		"compressed":   func(o *Options) { o.MaxDownload = 64 },
		"uncompressed": func(o *Options) { o.MaxBinary = 4096 },
	}
	for name, limit := range cases {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.publish(t, big)
			at := installAt(t, true)
			if err := at.port(s, limit).Install(context.Background()); !errors.Is(err, ErrTooLarge) {
				t.Fatalf("an oversized download gave %v", err)
			}
			at.untouched(t, "mdo", Marker)
		})
	}
	t.Run("unannounced", func(t *testing.T) {
		s := newSite(t)
		s.publish(t, big)
		packed := s.files[packedName]
		s.handlers["/"+packedName] = func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Transfer-Encoding", "chunked")
			for i := 0; i < len(packed); i += 32 {
				w.Write(packed[i:min(len(packed), i+32)])
				w.(http.Flusher).Flush()
			}
		}
		at := installAt(t, true)
		if err := at.port(s, func(o *Options) { o.MaxDownload = 64 }).Install(context.Background()); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("a download with no length that runs past the cap gave %v", err)
		}
		at.untouched(t, "mdo", Marker)
	})
}

func TestInstallKeepsTheOldProgramWhenTheDownloadBreaksOff(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	packed := s.files[packedName]
	s.handlers["/"+packedName] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100000")
		w.Write(packed[:len(packed)/2])
	}
	at := installAt(t, true)
	if err := at.port(s).Install(context.Background()); err == nil {
		t.Fatal("a cut-off download was installed")
	}
	at.untouched(t, "mdo", Marker)
}

func TestWithoutTheMarkerTheCommandIsShownAndNothingIsReplaced(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	at := installAt(t, false)
	p := at.port(s)
	plan := p.Plan()
	if plan.Route != ports.UpdateByCommand || plan.Command != "curl -fsSL https://mdo.nechja.io/install.sh | sh" {
		t.Fatalf("a copy not installed by the script got %+v", plan)
	}
	if err := p.Install(context.Background()); !errors.Is(err, ErrNotScripted) {
		t.Fatalf("installing over a copy not installed by the script gave %v", err)
	}
	at.untouched(t, "mdo")
	if len(s.requests()) != 0 {
		t.Fatalf("a copy that can't be updated still downloaded %q", s.requests())
	}
}

func TestAFolderThatCantBeWrittenGetsTheCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX directory permissions do not apply on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	at := installAt(t, true)
	if err := os.Chmod(at.dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(at.dir, 0o755) })
	p := at.port(s)
	if plan := p.Plan(); plan.Route != ports.UpdateByCommand {
		t.Fatalf("a read-only folder was offered an update in place: %+v", plan)
	}
	if err := p.Install(context.Background()); !errors.Is(err, ErrNotScripted) {
		t.Fatalf("installing into a read-only folder gave %v", err)
	}
	at.untouched(t, "mdo", Marker)
}

func TestWindowsGetsThePowerShellCommandAndNeverReplacesAnything(t *testing.T) {
	s := newSite(t)
	s.publish(t, []byte(newProgram))
	at := installAt(t, true)
	p := at.port(s, func(o *Options) { o.GOOS = "windows" })
	plan := p.Plan()
	if plan.Route != ports.UpdateByCommand || plan.Shell != "PowerShell" || plan.Command != "irm https://mdo.nechja.io/install.ps1 | iex" {
		t.Fatalf("windows got %+v", plan)
	}
	if err := p.Install(context.Background()); !errors.Is(err, ErrWindows) {
		t.Fatalf("installing on windows gave %v", err)
	}
	at.untouched(t, "mdo", Marker)
	if len(s.requests()) != 0 {
		t.Fatalf("windows downloaded %q", s.requests())
	}
}

func TestOnlyTheSiteOrThisComputerIsAnUpdateSource(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://mdo.nechja.io":            true,
		"http://127.0.0.1:8080":            true,
		"http://127.0.0.1":                 true,
		"http://mdo.nechja.io":             false,
		"https://mdo.nechja.io.evil.test":  false,
		"http://127.0.0.1.evil.test:80":    false,
		"https://127.0.0.1:8080":           false,
		"http://localhost:8080":            false,
		"http://user@127.0.0.1:8080":       false,
		"http://127.0.0.1:8080/elsewhere":  false,
		"http://127.0.0.1:8080/?x=1":       false,
		"http://10.0.0.1:8080":             false,
		"ftp://127.0.0.1":                  false,
		"https://mdo.nechja.io/other-path": false,
	} {
		if got := AllowedSource(raw); got != want {
			t.Errorf("AllowedSource(%q) = %v, want %v", raw, got, want)
		}
	}
	refused := NewPort(func(key string) string {
		if key == TestSourceEnv {
			return "http://example.invalid"
		}
		return ""
	}, testVersion)
	if _, err := refused.Latest(context.Background()); !errors.Is(err, ErrSource) {
		t.Fatalf("an override away from this computer gave %v", err)
	}
	if real := NewPort(func(string) string { return "" }, testVersion); real.o.Source != Site {
		t.Fatalf("the default source is %q", real.o.Source)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	elsewhere := newSite(t)
	elsewhere.publish(t, []byte(newProgram))
	s := newSite(t)
	s.handlers["/latest.json"] = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/latest.json", http.StatusFound)
	}
	if _, err := installAt(t, true).port(s).Latest(context.Background()); err == nil {
		t.Fatal("a redirect was followed")
	}
	if len(elsewhere.requests()) != 0 {
		t.Fatalf("the redirect target was asked: %q", elsewhere.requests())
	}
}
