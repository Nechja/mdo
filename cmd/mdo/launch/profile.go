package launch

import (
	"os"
	"path/filepath"
	"runtime"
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
	stops = append(stops, func() {
		runtime.GC()
		writeProfile(filepath.Join(dir, "heap.pprof"), "heap", 0)
		writeProfile(filepath.Join(dir, "allocs.pprof"), "allocs", 0)
		writeProfile(filepath.Join(dir, "goroutine.pprof"), "goroutine", 1)
	})
	return func() {
		for _, stop := range stops {
			stop()
		}
	}
}

func writeProfile(path, name string, debug int) {
	p := pprof.Lookup(name)
	if p == nil {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		return
	}
	_ = p.WriteTo(f, debug)
	_ = f.Close()
}
