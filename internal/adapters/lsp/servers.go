package lsp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/code"
)

type Options struct {
	LookPath func(file string) (string, error)
	Commands map[string]string
	ReadFile func(path string) ([]byte, error)
}

type Servers struct {
	lookPath func(string) (string, error)
	commands map[string]string
	readFile func(string) ([]byte, error)
}

var defaultServers = map[string][][]string{
	"go":         {{"gopls"}},
	"rust":       {{"rust-analyzer"}},
	"python":     {{"pyright-langserver", "--stdio"}, {"pylsp"}},
	"javascript": {{"typescript-language-server", "--stdio"}},
	"typescript": {{"typescript-language-server", "--stdio"}},
	"tsx":        {{"typescript-language-server", "--stdio"}},
	"c":          {{"clangd"}},
	"c++":        {{"clangd"}},
}

func New(o Options) *Servers {
	s := &Servers{lookPath: o.LookPath, readFile: o.ReadFile, commands: map[string]string{}}
	if s.lookPath == nil {
		s.lookPath = exec.LookPath
	}
	if s.readFile == nil {
		s.readFile = os.ReadFile
	}
	for lang, cmd := range o.Commands {
		s.commands[strings.ToLower(strings.TrimSpace(lang))] = cmd
	}
	return s
}

func (s *Servers) Find(language string) (code.ServerSpec, bool) {
	key := strings.ToLower(strings.TrimSpace(language))
	candidates := defaultServers[key]
	if override, ok := s.commands[key]; ok {
		fields := strings.Fields(override)
		if len(fields) == 0 || strings.EqualFold(fields[0], "off") {
			return code.ServerSpec{}, false
		}
		candidates = [][]string{fields}
	}
	for _, c := range candidates {
		resolved, err := s.lookPath(c[0])
		if err != nil {
			continue
		}
		return code.ServerSpec{Language: language, Name: filepath.Base(c[0]), Command: resolved, Args: append([]string(nil), c[1:]...)}, true
	}
	return code.ServerSpec{}, false
}

func (s *Servers) Start(ctx context.Context, spec code.ServerSpec, root string, events code.ServerEvents) (code.LanguageServer, error) {
	c, err := start(ctx, spec, root, events, s.readFile)
	if err != nil {
		return nil, err
	}
	return c, nil
}
