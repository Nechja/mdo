package proofing

import (
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/BurntSushi/toml"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const guideTitle = "─ Setup Guide "

func openGuide(tm *rig.Term) {
	palette(tm, "Setup Guide…")
	tm.WaitFor(guideTitle)
}

func aiStepRow(t testing.TB, s *rig.Screen) string {
	t.Helper()
	_, y := find(t, s, "Writing help (AI)")
	return s.Line(y)
}

func grammarSettings(t testing.TB, tm *rig.Term) map[string]any {
	t.Helper()
	tree := map[string]any{}
	if _, err := toml.DecodeFile(configFile(tm), &tree); err != nil {
		t.Fatal(err)
	}
	g, _ := tree["grammar"].(map[string]any)
	return g
}

type countingServer struct{ hits atomic.Int64 }

func (c *countingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.hits.Add(1)
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"object":"list","data":[{"id":"remote-model"}]}`))
}

func otherAddress(t testing.TB) (string, *countingServer) {
	t.Helper()
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil || ipnet.IP.IsLinkLocalUnicast() {
			continue
		}
		l, err := net.Listen("tcp", ipnet.IP.String()+":0")
		if err != nil {
			continue
		}
		c := &countingServer{}
		srv := &http.Server{Handler: c}
		go srv.Serve(l)
		t.Cleanup(func() { srv.Close() })
		return l.Addr().String(), c
	}
	return "", nil
}

func TestUJGuideOffersALocalModelServerAndUsesItOnFinish(t *testing.T) {
	t.Parallel()
	f := newFakeModelServer(t, "mistral:7b")
	remote, outside := otherAddress(t)
	servers := map[string]string{"Ollama": f.base(), "llama.cpp": "http://" + closedPort(t) + "/v1"}
	if remote != "" {
		servers["LM Studio"] = "http://" + remote + "/v1"
	}
	tm := session{files: map[string]string{"Note.md": "# Note\n"}, open: "Note.md", config: detectConfig(servers)}.start(t)
	tm.WaitFor("# Note")
	openGuide(tm)
	tm.WaitFor("◂ Off ▸")
	tm.Press("end", "up")
	s := tm.WaitFor("› Writing help (AI)")
	if row := aiStepRow(t, s); !strings.Contains(row, "◂ Off ▸") {
		t.Fatalf("the AI step must default to Off with a choice beside it: %q\n%s", row, s.Text())
	}
	tm.Press("right")
	s = tm.WaitFor("Ollama (local)")
	tm.WaitFor("on Ollama locally.")
	if strings.Contains(s.Text(), "Use LM Studio") {
		t.Fatalf("the guide offered a server on another computer:\n%s", s.Text())
	}
	tm.Press("right")
	tm.WaitFor("◂ Off ▸")
	tm.Press("left")
	tm.WaitFor("◂ Ollama (local) ▸")
	tm.Press("end", "enter")
	tm.WaitGone(guideTitle)
	waitFile(t, tm, configFile(tm), `model = "mistral:7b"`)
	g := grammarSettings(t, tm)
	if g["enabled"] != true || g["provider"] != "openai-compatible" || g["base_url"] != f.base() || g["model"] != "mistral:7b" {
		t.Fatalf("grammar settings after choosing the local server: %v", g)
	}
	if n := f.chatCount(); n != 0 {
		t.Fatalf("the guide sent %d texts to the model server", n)
	}
	if outside != nil && outside.hits.Load() != 0 {
		t.Fatalf("the guide contacted %s, which is not this computer", remote)
	}
	harness.Quit(t, tm)
}

func TestUJGuideLeavesWritingHelpOffWhenNoLocalServerAnswers(t *testing.T) {
	t.Parallel()
	tm := session{files: map[string]string{"Note.md": "# Note\n"}, open: "Note.md", config: detectConfig(map[string]string{
		"Ollama": "http://" + closedPort(t) + "/v1", "LM Studio": "http://" + closedPort(t) + "/v1", "llama.cpp": "http://" + closedPort(t) + "/v1",
	})}.start(t)
	tm.WaitFor("# Note")
	before := grammarSettings(t, tm)
	openGuide(tm)
	s := tm.WaitForFunc("the AI step to settle on Off", func(s *rig.Screen) bool {
		row := aiStepRow(t, s)
		return strings.Contains(row, "Off") && !strings.Contains(row, "scanning")
	})
	row := aiStepRow(t, s)
	if strings.Contains(row, "◂") || strings.HasSuffix(strings.TrimRight(row, " │"), " ▸") {
		t.Fatalf("with nothing found the AI step must be a single row, not a choice: %q", row)
	}
	tm.Press("end", "up")
	tm.WaitFor("› Writing help (AI)")
	tm.WaitFor("No local server found")
	tm.Press("right", "left", "space")
	s = tm.WaitFor("No local server found")
	if strings.Contains(aiStepRow(t, s), "(local)") {
		t.Fatalf("a server was offered although none answered:\n%s", s.Text())
	}
	tm.Press("enter", "enter")
	tm.WaitGone(guideTitle)
	after := grammarSettings(t, tm)
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("the guide changed grammar.%s from %v to %v", k, v, after[k])
		}
	}
	tm.WaitFor("Setup saved")

	palette(tm, setupCommand)
	tm.WaitFor("Built-in rules")
	tm.WaitFor(setupTitle)
	tm.Press("esc")
	tm.WaitGone(setupTitle)
	harness.Quit(t, tm)
}
