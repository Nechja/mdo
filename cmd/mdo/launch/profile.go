package launch

import (
	"os"
	"path/filepath"
	"runtime/pprof"
	"runtime/trace"
)

func startProfile(dir string) (stop func()) {
	if dir == "" || os.MkdirAll(dir, 0o700) != nil {
		return func() {}
	}
	stops := []func(){}
	if cpu, err := os.Create(filepath.Join(dir, "cpu.pprof")); err == nil && pprof.StartCPUProfile(cpu) == nil {
		stops = append(stops, pprof.StopCPUProfile, func() { cpu.Close() })
	}
	if os.Getenv("MDO_TRACE") != "" {
		if events, err := os.Create(filepath.Join(dir, "trace.out")); err == nil && trace.Start(events) == nil {
			stops = append(stops, trace.Stop, func() { events.Close() })
		}
	}
	return func() {
		for _, stop := range stops {
			stop()
		}
	}
}
