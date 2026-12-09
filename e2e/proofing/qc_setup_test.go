package proofing

import (
	"strings"
	"testing"
)

func TestQCSetupMarksTheConfiguredServerCurrentWhenItsURLLacksV1(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, "llama3.2:latest", "mistral:7b")
	config := modelConfig(f.srv.URL, "mistral:7b") + detectConfig(map[string]string{
		"Ollama": "http://" + closedPort(t) + "/v1", "LM Studio": "http://" + closedPort(t) + "/v1", "llama.cpp": "http://" + closedPort(t) + "/v1",
	})
	tm := session{files: map[string]string{"Model.md": modelNote}, open: "Model.md", config: config}.start(t)
	tm.WaitFor("# Model")
	openSetup(tm)
	s := tm.WaitFor(f.host() + " · 2 models")
	_, y := find(t, s, "Configured server")
	if row := s.Line(y); !strings.Contains(row, "current") {
		t.Fatalf("the configured server row should be the current choice: %q", row)
	}
	tm.Press("enter")
	tm.WaitFor("Model on " + f.host())
	tm.ExpectNoText("Custom model server")
}
