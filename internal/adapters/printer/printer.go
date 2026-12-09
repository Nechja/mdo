package printer

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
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

func WithBase(page, dir string) string {
	if dir == "" {
		return page
	}
	base := (&url.URL{Scheme: "file", Path: filepath.ToSlash(dir) + "/"}).String()
	tag := `<base href="` + strings.ReplaceAll(base, `"`, "%22") + `">`
	if at := strings.Index(page, "<head>"); at >= 0 {
		return page[:at+len("<head>")] + "\n" + tag + page[at+len("<head>"):]
	}
	return tag + page
}

var remoteSource = regexp.MustCompile(`(?i)(<img\b[^>]*?\bsrc\s*=\s*)("(?:https?:)?//[^"]*"|'(?:https?:)?//[^']*')`)

const blockedPicture = `"data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIzMjAiIGhlaWdodD0iNDgiPjxyZWN0IHg9IjIiIHk9IjIiIHdpZHRoPSIzMTYiIGhlaWdodD0iNDQiIHJ4PSI2IiBmaWxsPSJub25lIiBzdHJva2U9IiM4ODgiIHN0cm9rZS1kYXNoYXJyYXk9IjYgNSIvPjx0ZXh0IHg9IjE2MCIgeT0iMzAiIGZvbnQtZmFtaWx5PSJzYW5zLXNlcmlmIiBmb250LXNpemU9IjE0IiBmaWxsPSIjODg4IiB0ZXh0LWFuY2hvcj0ibWlkZGxlIj53ZWIgcGljdHVyZSBub3QgbG9hZGVkPC90ZXh0Pjwvc3ZnPg==" data-remote="blocked"`

func Offline(page string) string {
	return remoteSource.ReplaceAllString(page, "${1}"+blockedPicture)
}

func PDF(browser, page string) ([]byte, error) { return Print(browser, page, false) }

func Print(browser, page string, remote bool) ([]byte, error) {
	if !remote {
		page = Offline(page)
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
