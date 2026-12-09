package ui

import (
	"testing"

	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/proofing"
)

type quietSource struct{}

func (quietSource) Kind() proofing.Kind                                         { return proofing.Spelling }
func (quietSource) Problems(plugin.Document) []proofing.Problem                 { return nil }
func (quietSource) Actions(plugin.Document, proofing.Problem) []plugin.MenuItem { return nil }
func (quietSource) Fix(plugin.Document, proofing.Problem) bool                  { return false }
func (quietSource) Dismiss(plugin.Document, proofing.Problem)                   {}
func (quietSource) Revision() uint64                                            { return 0 }

type proofingProbe struct {
	id  string
	hub *proofing.Hub
}

func (p *proofingProbe) Manifest() plugin.Manifest { return plugin.Manifest{ID: p.id} }

func (p *proofingProbe) Activate(h plugin.Host) { p.hub = proofing.Attach(h, p.id, quietSource{}) }

func TestEachShellHasItsOwnProofingHub(t *testing.T) {
	first, second := &proofingProbe{id: "first"}, &proofingProbe{id: "second"}
	newHarness(t, nil, first, second)
	if first.hub == nil || first.hub != second.hub {
		t.Fatal("plugins in one shell did not share a proofing hub")
	}
	other := &proofingProbe{id: "first"}
	newHarness(t, nil, other)
	if other.hub == first.hub {
		t.Fatal("a second shell reused the first shell's proofing hub")
	}
}
