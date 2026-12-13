package voice

import (
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"mdoffice/internal/ports"
)

const (
	defaultSTTTimeout     = 30 * time.Second
	defaultSummaryTimeout = 30 * time.Second
	maxReplyBytes         = 4 << 20
	maxRecordBytes        = 16000 * 2 * 120
)

type Port struct {
	lookPath func(string) (string, error)
	client   *http.Client
	goos     string
}

var _ ports.VoiceBackend = (*Port)(nil)

func NewPort() ports.VoiceBackend {
	return newPort(exec.LookPath, nil)
}

func newPort(lookPath func(string) (string, error), client *http.Client) *Port {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	c := &http.Client{}
	if client != nil {
		*c = *client
	}
	c.CheckRedirect = refuseRedirect
	return &Port{lookPath: lookPath, client: c, goos: runtime.GOOS}
}

func (p *Port) Probe(piperDir string) ports.VoiceCapabilities {
	rec, _ := p.findRecorder()
	spk, _ := p.findSpeaker("auto", piperDir, "")
	return ports.VoiceCapabilities{
		Recorder: rec,
		Speaker:  spk,
	}
}
