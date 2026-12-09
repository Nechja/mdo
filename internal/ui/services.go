package ui

import (
	"errors"

	"mdoffice/internal/ports"
)

var errUnavailable = errors.New("not available here")

type noOpener struct{}

func (noOpener) Open(string) error { return errUnavailable }

type noPrinter struct{}

func (noPrinter) Browser(string) string { return "" }

func (noPrinter) PDF(string, string, bool) ([]byte, error) { return nil, errUnavailable }

type noVaultFiles struct{}

func (noVaultFiles) Root(vault, document string) string { return vault }

func (noVaultFiles) Picture(string, string, int64) ([]byte, string, error) {
	return nil, "", errUnavailable
}

func (noVaultFiles) CheckTarget(func(string) error, string, string) error { return errUnavailable }

func (noVaultFiles) Lexical(string, string) bool { return false }

func (noVaultFiles) IsLink(string) bool { return false }

func (noVaultFiles) Exists(string) bool { return false }

func withDefaults(s ports.Services) ports.Services {
	if s.Opener == nil {
		s.Opener = noOpener{}
	}
	if s.Printer == nil {
		s.Printer = noPrinter{}
	}
	if s.VaultFiles == nil {
		s.VaultFiles = noVaultFiles{}
	}
	return s
}

func (h *host) Opener() ports.Opener { return h.m.opts.Services.Opener }

func (h *host) Printer() ports.Printer { return h.m.opts.Services.Printer }

func (h *host) VaultFiles() ports.VaultFiles { return h.m.opts.Services.VaultFiles }

func (h *host) Getenv(key string) string { return h.m.opts.Getenv(key) }

func (h *host) Shared(key string, create func() any) any {
	if v, ok := h.m.shared[key]; ok {
		return v
	}
	if h.m.shared == nil {
		h.m.shared = map[string]any{}
	}
	v := create()
	h.m.shared[key] = v
	return v
}
