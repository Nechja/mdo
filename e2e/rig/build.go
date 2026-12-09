package rig

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	envTimeout   = "MDO_E2E_TIMEOUT"
	envKeyboard  = "MDO_E2E_KEYBOARD"
	envCoverDir  = "MDO_E2E_COVERDIR"
	envRace      = "MDO_E2E_RACE"
	envArtifacts = "MDO_E2E_ARTIFACTS"
	envSnapshots = "MDO_SNAPSHOTS"
	envUpdate    = "MDO_E2E_UPDATE"
	envChrome    = "MDO_E2E_CHROME"
	envScale     = "MDO_SNAPSHOT_SCALE"
)

func envBool(name string) bool {
	v, err := strconv.ParseBool(os.Getenv(name))
	return err == nil && v
}

func snapshotsEnabled() bool { return envBool(envSnapshots) }

func defaultTimeout(t testing.TB, fromOptions time.Duration) time.Duration {
	if fromOptions > 0 {
		return fromOptions
	}
	if v := os.Getenv(envTimeout); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			t.Fatalf("rig: %s=%q is not a positive duration such as 20s", envTimeout, v)
		}
		return d
	}
	return 5 * time.Second
}

func defaultKeyboard(t testing.TB) Keyboard {
	switch v := os.Getenv(envKeyboard); v {
	case "", "legacy":
		return KeyboardLegacy
	case "kitty":
		return KeyboardKitty
	default:
		t.Fatalf("rig: %s=%q, want legacy or kitty", envKeyboard, v)
		return KeyboardLegacy
	}
}

var updateFlag = flag.Bool("update", false, "rewrite golden files (rig.ExpectGolden)")

func Updating() bool {
	return *updateFlag || envBool(envUpdate)
}

type build struct {
	once sync.Once
	path string
	err  error
}

var (
	buildsMu sync.Mutex
	builds   = map[string]*build{}
)

func Build(t testing.TB, pkg string) string {
	t.Helper()
	buildsMu.Lock()
	b := builds[pkg]
	if b == nil {
		b = &build{}
		builds[pkg] = b
	}
	buildsMu.Unlock()

	b.once.Do(func() { b.path, b.err = buildPackage(pkg) })
	if b.err != nil {
		t.Fatalf("rig.Build(%q): %v", pkg, b.err)
	}
	return b.path
}

func buildPackage(pkg string) (string, error) {
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	args := []string{"build"}
	if os.Getenv(envCoverDir) != "" {
		args = append(args, "-cover")
	}
	if envBool(envRace) {
		args = append(args, "-race")
	}

	sum := sha256.Sum256([]byte(root + "\x00" + pkg + "\x00" + strings.Join(args, " ")))
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("mdo-e2e-%d", os.Getuid()), fmt.Sprintf("%x", sum[:8]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Base(pkg)
	if name == "." || name == "/" || name == "" {
		name = "app"
	}
	final := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath) //nolint:errcheck

	cmd := exec.Command("go", append(args, "-o", tmpPath, pkg)...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {

		_ = os.Remove(tmpPath)
		_ = os.Remove(dir)
		return "", fmt.Errorf("go %s: %v\n%s", strings.Join(cmd.Args[1:], " "), err, out)
	}
	if err := os.Rename(tmpPath, final); err != nil {
		return "", err
	}
	return final, nil
}

var moduleRoot = sync.OnceValues(func() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("rig: no go.mod above the working directory")
		}
		dir = parent
	}
})
