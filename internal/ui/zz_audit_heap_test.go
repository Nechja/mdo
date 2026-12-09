package ui

import (
	"io"
	"runtime/pprof"
)

func pprofWriteHeap(w io.Writer) { pprof.Lookup("heap").WriteTo(w, 0) }
