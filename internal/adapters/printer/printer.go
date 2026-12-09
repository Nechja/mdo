package printer

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/printpage"
)

const Timeout = 90 * time.Second

var browserNames = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"}

func Find(configured string) string {
	if configured = strings.TrimSpace(configured); configured != "" {
		if path, err := exec.LookPath(configured); err == nil {
			return path
		}
		return ""
	}
	for _, name := range browserNames {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func Print(browser, page string, remote bool) ([]byte, error) {
	if !remote {
		page = printpage.Offline(page)
	}
	if browser == "" {
		return nil, errors.New("no Chrome or Chromium on PATH")
	}
	dir, err := os.MkdirTemp("", "mdo-export-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	source, out := filepath.Join(dir, "page.html"), filepath.Join(dir, "page.pdf")
	if err := os.WriteFile(source, []byte(page), 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	args := []string{
		"--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--user-data-dir=" + filepath.Join(dir, "profile"), "--no-pdf-header-footer",
		"--print-to-pdf=" + out, (&url.URL{Scheme: "file", Path: filepath.ToSlash(source)}).String(),
	}
	if !remote {
		args = append([]string{"--host-resolver-rules=MAP * ~NOTFOUND", "--disable-background-networking"}, args...)
	}
	if os.Geteuid() == 0 {
		args = append([]string{"--no-sandbox"}, args...)
	}
	output, err := exec.CommandContext(ctx, browser, args...).CombinedOutput()
	if ctx.Err() != nil {
		return nil, errors.New("the browser took too long to print the page")
	}
	data, readErr := os.ReadFile(out)
	if readErr != nil {
		if err == nil {
			err = readErr
		}
		return nil, fmt.Errorf("the browser did not produce a PDF: %v %s", err, lastLine(string(output)))
	}
	return data, nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

type Port struct{}

func NewPort() Port { return Port{} }

func (Port) Browser(configured string) string { return Find(configured) }

func (Port) PDF(browser, page string, remote bool) ([]byte, error) {
	return Print(browser, page, remote)
}
