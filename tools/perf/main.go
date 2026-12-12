package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const usageText = `perf: benchmarking, profiling, and memory/leak checks for mdo.

Usage:
  go run ./tools/perf <command> [flags]

Commands:
  bench      Run benchmarks with -benchmem, save baselines, or compare via benchstat
  profile    Capture CPU/memory/trace profiles for a benchmark and show top hotspots
  memcheck   Run memory retention, goroutine leak, and allocation budget checks
  race       Run tests with the Go race detector
  check      Run memcheck plus a fast benchmark pass across hot paths

Live session profiling:
  MDO_PPROF=.perf/live ./mdo ...              write cpu/heap/allocs/goroutine profiles on exit
  MDO_PPROF=.perf/live MDO_TRACE=1 ./mdo ...  also write trace.out

Run "go run ./tools/perf <command> -h" for command-specific flags.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "bench":
		err = runBench(os.Args[2:])
	case "profile":
		err = runProfile(os.Args[2:])
	case "memcheck":
		err = runMemcheck(os.Args[2:])
	case "race":
		err = runRace(os.Args[2:])
	case "check":
		err = runCheck(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usageText)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "perf %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func splitPkgs(s string) []string {
	var out []string
	for _, f := range strings.Fields(s) {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func runBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	pkg := fs.String("pkg", "./internal/... ./cmd/...", "space-separated package patterns")
	bench := fs.String("bench", ".", "benchmark regexp")
	count := fs.Int("count", 1, "number of benchmark iterations (-count)")
	benchtime := fs.String("benchtime", "200ms", "benchmark duration (-benchtime)")
	save := fs.String("save", "", "save raw benchmark output to this file (e.g. .perf/baseline.txt)")
	compare := fs.String("compare", "", "compare current results against a saved baseline file via benchstat")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cmdArgs := []string{
		"test",
		"-run=^$",
		"-bench=" + *bench,
		"-benchmem",
		"-benchtime=" + *benchtime,
		fmt.Sprintf("-count=%d", *count),
	}
	cmdArgs = append(cmdArgs, splitPkgs(*pkg)...)

	var buf bytes.Buffer
	w := io.MultiWriter(os.Stdout, &buf)
	if err := execStreaming("go", cmdArgs, w, os.Stderr); err != nil {
		return err
	}

	if *save != "" {
		if err := os.MkdirAll(filepath.Dir(*save), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*save, buf.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Printf("\nSaved benchmark results to %s\n", *save)
	}

	if *compare != "" {
		curPath := *save
		if curPath == "" {
			tmp, err := os.CreateTemp("", "mdo-bench-*.txt")
			if err != nil {
				return err
			}
			curPath = tmp.Name()
			defer os.Remove(curPath)
			if _, err := tmp.Write(buf.Bytes()); err != nil {
				tmp.Close()
				return err
			}
			tmp.Close()
		}
		benchstat, err := exec.LookPath("benchstat")
		if err != nil {
			return fmt.Errorf("benchstat not found on PATH; install with: go install golang.org/x/perf/cmd/benchstat@latest")
		}
		fmt.Printf("\n=== benchstat (%s vs current) ===\n", *compare)
		return execStreaming(benchstat, []string{*compare, curPath}, os.Stdout, os.Stderr)
	}
	return nil
}

func runProfile(args []string) error {
	fs := flag.NewFlagSet("profile", flag.ContinueOnError)
	pkg := fs.String("pkg", "./internal/ui", "single package to profile")
	bench := fs.String("bench", "BenchmarkUIIdleRender", "benchmark regexp")
	benchtime := fs.String("benchtime", "1s", "benchmark duration")
	outDir := fs.String("out", ".perf/profiles", "output directory for profiles")
	withTrace := fs.Bool("trace", false, "also capture execution trace.out")
	topN := fs.Int("top", 15, "number of top pprof entries to display")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	cpuPath := filepath.Join(*outDir, "cpu.pprof")
	memPath := filepath.Join(*outDir, "mem.pprof")
	tracePath := filepath.Join(*outDir, "trace.out")

	cmdArgs := []string{
		"test",
		"-run=^$",
		"-bench=" + *bench,
		"-benchmem",
		"-benchtime=" + *benchtime,
		"-cpuprofile=" + cpuPath,
		"-memprofile=" + memPath,
	}
	if *withTrace {
		cmdArgs = append(cmdArgs, "-trace="+tracePath)
	}
	cmdArgs = append(cmdArgs, *pkg)

	if err := execStreaming("go", cmdArgs, os.Stdout, os.Stderr); err != nil {
		return err
	}

	nodeFlag := fmt.Sprintf("-nodecount=%d", *topN)
	fmt.Println("\n=== Top CPU ===")
	_ = execStreaming("go", []string{"tool", "pprof", "-top", nodeFlag, cpuPath}, os.Stdout, os.Stderr)

	fmt.Println("\n=== Top Memory (alloc_space) ===")
	_ = execStreaming("go", []string{"tool", "pprof", "-top", "-alloc_space", nodeFlag, memPath}, os.Stdout, os.Stderr)

	fmt.Println("\n=== Top Memory (inuse_space) ===")
	_ = execStreaming("go", []string{"tool", "pprof", "-top", "-inuse_space", nodeFlag, memPath}, os.Stdout, os.Stderr)

	fmt.Printf("\nProfiles saved in %s\n", *outDir)
	fmt.Printf("  Interactive CPU:  go tool pprof -http=:0 %s\n", cpuPath)
	fmt.Printf("  Interactive Mem:  go tool pprof -http=:0 -alloc_space %s\n", memPath)
	if *withTrace {
		fmt.Printf("  Execution trace:  go tool trace %s\n", tracePath)
	}
	return nil
}

func runMemcheck(args []string) error {
	fs := flag.NewFlagSet("memcheck", flag.ContinueOnError)
	pkg := fs.String("pkg", "./internal/... ./cmd/...", "space-separated package patterns")
	race := fs.Bool("race", true, "enable the Go race detector")
	verbose := fs.Bool("v", true, "verbose test output")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cmdArgs := []string{"test", "-count=1", "-run=TestMem|TestGoroutine|TestAlloc"}
	if *race {
		cmdArgs = append(cmdArgs, "-race")
	}
	if *verbose {
		cmdArgs = append(cmdArgs, "-v")
	}
	cmdArgs = append(cmdArgs, splitPkgs(*pkg)...)
	return execStreaming("go", cmdArgs, os.Stdout, os.Stderr)
}

func runRace(args []string) error {
	fs := flag.NewFlagSet("race", flag.ContinueOnError)
	pkg := fs.String("pkg", "./internal/ui/... ./internal/app/... ./internal/plugin/... ./cmd/...", "space-separated package patterns")
	timeout := fs.String("timeout", "5m", "test timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cmdArgs := []string{"test", "-race", "-count=1", "-timeout=" + *timeout}
	cmdArgs = append(cmdArgs, splitPkgs(*pkg)...)
	return execStreaming("go", cmdArgs, os.Stdout, os.Stderr)
}

func runCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	race := fs.Bool("race", true, "enable -race during memcheck")
	if err := fs.Parse(args); err != nil {
		return err
	}

	fmt.Println("=== 1/2 Memory, Goroutine Leak & Allocation Budget Checks ===")
	memArgs := []string{"-v=true", "-pkg=./internal/ui ./internal/ui/draw ./internal/core/buffer"}
	if !*race {
		memArgs = append(memArgs, "-race=false")
	}
	if err := runMemcheck(memArgs); err != nil {
		return err
	}

	fmt.Println("\n=== 2/2 Hot-Path Benchmark Sanity Pass ===")
	return runBench([]string{
		"-pkg=./internal/ui ./internal/ui/editor ./internal/ui/draw ./internal/core/buffer ./internal/core/sheet ./internal/core/markdown",
		"-benchtime=50ms",
	})
}

func execStreaming(name string, args []string, stdout, stderr io.Writer) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
