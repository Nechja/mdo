package ui

import (
	"errors"
	"slices"
	"testing"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type fakeOpener struct{ opened []string }

func (f *fakeOpener) Open(target string) error {
	f.opened = append(f.opened, target)
	return nil
}

type fakePrinter struct{ pages []string }

func (f *fakePrinter) Browser(configured string) string { return "fake-" + configured }

func (f *fakePrinter) PDF(browser, page string, remote bool) ([]byte, error) {
	f.pages = append(f.pages, page)
	return []byte("%PDF " + browser), nil
}

type servicesProbe struct {
	h plugin.Host
}

func (p *servicesProbe) Manifest() plugin.Manifest { return plugin.Manifest{ID: "services-probe"} }

func (p *servicesProbe) Activate(h plugin.Host) { p.h = h }

func TestPluginsReachSideEffectsThroughTheServicesTheShellWasGiven(t *testing.T) {
	opener, printer := &fakeOpener{}, &fakePrinter{}
	probe := &servicesProbe{}
	newHarnessWith(t, nil, func(o *Options) {
		o.Services = ports.Services{Opener: opener, Printer: printer}
		o.Getenv = func(key string) string { return "value of " + key }
	}, probe)
	if err := probe.h.Opener().Open("https://example.invalid/"); err != nil || !slices.Equal(opener.opened, []string{"https://example.invalid/"}) {
		t.Fatalf("opener got %v, %v", opener.opened, err)
	}
	pdf, err := probe.h.Printer().PDF(probe.h.Printer().Browser("chrome"), "<p>hi</p>", false)
	if err != nil || string(pdf) != "%PDF fake-chrome" || len(printer.pages) != 1 {
		t.Fatalf("printer got %q, %v, %v", pdf, err, printer.pages)
	}
	if got := probe.h.Getenv("HOME"); got != "value of HOME" {
		t.Fatalf("getenv = %q", got)
	}
	if _, _, err := probe.h.VaultFiles().Picture("/vault", "/vault/a.png", 10); err == nil {
		t.Fatal("a shell given no vault files service read a picture")
	}
}

func TestAShellGivenNoServicesRefusesSideEffects(t *testing.T) {
	probe := &servicesProbe{}
	newHarness(t, nil, probe)
	if err := probe.h.Opener().Open("https://example.invalid/"); !errors.Is(err, errUnavailable) {
		t.Fatalf("open = %v", err)
	}
	if browser := probe.h.Printer().Browser(""); browser != "" {
		t.Fatalf("browser = %q", browser)
	}
	if probe.h.Getenv("HOME") != "" {
		t.Fatal("a shell without an environment leaked one")
	}
}
