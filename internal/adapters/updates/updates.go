package updates

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mdoffice/internal/ports"
)

const (
	Site          = "https://mdo.nechja.io"
	Marker        = ".mdo-installed-by-script"
	TestSourceEnv = "MDO_UPDATE_TEST_SOURCE"

	unixCommand    = "curl -fsSL " + Site + "/install.sh | sh"
	windowsCommand = "irm " + Site + "/install.ps1 | iex"

	maxIndex       = 64 << 10
	MaxDownload    = 64 << 20
	MaxBinary      = 128 << 20
	tempPattern    = ".mdo-update-*"
	executableMode = 0o755
)

var (
	ErrSource      = errors.New("updates come only from mdo.nechja.io")
	ErrTooLarge    = errors.New("the download is larger than an MDO release can be")
	ErrChecksum    = errors.New("the download does not match its published checksum")
	ErrNotScripted = errors.New("this copy of MDO was not installed by the install script, or its folder can't be written to")
	ErrWindows     = errors.New("MDO updates itself only on Linux and macOS")
	ErrEmpty       = errors.New("the download holds no program")
	ErrOffline     = errors.New("couldn't reach mdo.nechja.io")
)

type Options struct {
	Source      string
	Version     string
	GOOS        string
	GOARCH      string
	Executable  func() (string, error)
	MaxDownload int64
	MaxBinary   int64
}

type Port struct {
	o      Options
	client *http.Client
}

func NewPort(getenv ports.Env, version string) *Port {
	source := Site
	if override := getenv(TestSourceEnv); override != "" {
		source = override
	}
	return New(Options{Source: source, Version: version})
}

func New(o Options) *Port {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
	if o.Executable == nil {
		o.Executable = os.Executable
	}
	if o.MaxDownload <= 0 {
		o.MaxDownload = MaxDownload
	}
	if o.MaxBinary <= 0 {
		o.MaxBinary = MaxBinary
	}
	o.Source = strings.TrimSuffix(o.Source, "/")
	client := &http.Client{
		Timeout:       60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Port{o: o, client: client}
}

func AllowedSource(raw string) bool {
	if raw == Site {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.User == nil &&
		(u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}

func (p *Port) Latest(ctx context.Context) (ports.Release, error) {
	data, err := p.fetch(ctx, "latest.json", maxIndex)
	if err != nil {
		return ports.Release{}, err
	}
	var raw struct {
		Version string `json:"version"`
		Commit  string `json:"commit"`
		BuiltAt string `json:"builtAt"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return ports.Release{}, fmt.Errorf("the release notice can't be read: %w", err)
	}
	if strings.TrimSpace(raw.Version) == "" {
		return ports.Release{}, errors.New("the release notice names no version")
	}
	built, _ := time.Parse(time.RFC3339, raw.BuiltAt)
	return ports.Release{Version: raw.Version, Commit: raw.Commit, BuiltAt: built}, nil
}

func (p *Port) Plan() ports.UpdatePlan {
	if p.o.GOOS == "windows" {
		return ports.UpdatePlan{Route: ports.UpdateByCommand, Shell: "PowerShell", Command: windowsCommand}
	}
	if _, err := p.target(); err != nil {
		return ports.UpdatePlan{Route: ports.UpdateByCommand, Shell: "a terminal", Command: unixCommand}
	}
	return ports.UpdatePlan{Route: ports.UpdateInPlace}
}

func (p *Port) Install(ctx context.Context) error {
	if p.o.GOOS == "windows" {
		return ErrWindows
	}
	exe, err := p.target()
	if err != nil {
		return err
	}
	name := fmt.Sprintf("mdo-%s-%s.gz", p.o.GOOS, p.o.GOARCH)
	sums, err := p.fetch(ctx, "SHA256SUMS", maxIndex)
	if err != nil {
		return err
	}
	want, ok := checksum(sums, name)
	if !ok {
		return fmt.Errorf("%s is not published", name)
	}
	dir := filepath.Dir(exe)
	packed, err := os.CreateTemp(dir, tempPattern+".gz")
	if err != nil {
		return err
	}
	defer os.Remove(packed.Name())
	defer packed.Close()
	if err := p.download(ctx, name, packed, want); err != nil {
		return err
	}
	if _, err := packed.Seek(0, io.SeekStart); err != nil {
		return err
	}
	fresh, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return err
	}
	replaced := false
	defer func() {
		if !replaced {
			fresh.Close()
			os.Remove(fresh.Name())
		}
	}()
	if err := p.unpack(packed, fresh); err != nil {
		return err
	}
	if err := fresh.Chmod(executableMode); err != nil {
		return err
	}
	if err := fresh.Sync(); err != nil {
		return err
	}
	if err := fresh.Close(); err != nil {
		return err
	}
	if err := os.Rename(fresh.Name(), exe); err != nil {
		return err
	}
	replaced = true
	return nil
}

func (p *Port) target() (string, error) {
	exe, err := p.o.Executable()
	if err != nil {
		return "", ErrNotScripted
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", ErrNotScripted
	}
	dir := filepath.Dir(exe)
	if info, err := os.Stat(filepath.Join(dir, Marker)); err != nil || !info.Mode().IsRegular() {
		return "", ErrNotScripted
	}
	probe, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return "", ErrNotScripted
	}
	probe.Close()
	os.Remove(probe.Name())
	return exe, nil
}

func (p *Port) request(ctx context.Context, name string, limit int64) (*http.Response, error) {
	if !AllowedSource(p.o.Source) {
		return nil, ErrSource
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.o.Source+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mdo/"+p.o.Version)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, offline(ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s answered %s", Site, resp.Status)
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return nil, ErrTooLarge
	}
	return resp, nil
}

func (p *Port) fetch(ctx context.Context, name string, limit int64) ([]byte, error) {
	resp, err := p.request(ctx, name, limit)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, offline(ctx, err)
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

func (p *Port) download(ctx context.Context, name string, to io.Writer, want string) error {
	resp, err := p.request(ctx, name, p.o.MaxDownload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(to, sum), io.LimitReader(resp.Body, p.o.MaxDownload+1))
	if err != nil {
		return offline(ctx, err)
	}
	if n > p.o.MaxDownload {
		return ErrTooLarge
	}
	if hex.EncodeToString(sum.Sum(nil)) != want {
		return ErrChecksum
	}
	return nil
}

func (p *Port) unpack(from io.Reader, to io.Writer) error {
	gz, err := gzip.NewReader(from)
	if err != nil {
		return err
	}
	defer gz.Close()
	n, err := io.Copy(to, io.LimitReader(gz, p.o.MaxBinary+1))
	if err != nil {
		return err
	}
	if n > p.o.MaxBinary {
		return ErrTooLarge
	}
	if n == 0 {
		return ErrEmpty
	}
	return nil
}

func offline(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w in time", ErrOffline)
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return err
	}
	return ErrOffline
}

func checksum(sums []byte, name string) (string, bool) {
	for line := range strings.SplitSeq(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}
