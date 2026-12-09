package fuzzy

import (
	"cmp"
	"runtime"
	"slices"
	"sync"
)

type Result struct {
	Index int
	Text  string
	Score int

	Positions []int
}

func Rank(pattern string, items []string) []Result {
	return RankN(pattern, items, 0)
}

func RankN(pattern string, items []string, limit int) []Result {
	return RankFunc(pattern, len(items), func(i int) string { return items[i] }, limit)
}

type scored struct {
	idx   int32
	score int32
	size  int32
}

const parallelThreshold = 4096

func RankFunc(pattern string, n int, text func(i int) string, limit int) []Result {
	p := Compile(pattern)
	if p.Empty() {
		if limit > 0 && limit < n {
			n = limit
		}
		out := make([]Result, n)
		for i := range out {
			out[i] = Result{Index: i, Text: text(i)}
		}
		return out
	}

	scoreRange := func(lo, hi int) []scored {
		s := scratchPool.Get().(*scratch)
		var dst []scored
		for i := lo; i < hi; i++ {
			t := text(i)
			sc, ok := p.score(s, t, false)
			if !ok {
				continue
			}
			hit := scored{idx: int32(i), score: int32(sc), size: int32(len(t))}
			switch {
			case limit <= 0:
				dst = append(dst, hit)
			case len(dst) < limit:
				dst = append(dst, hit)
				for c := len(dst) - 1; c > 0; {
					parent := (c - 1) / 2
					if compareScored(dst[c], dst[parent]) <= 0 {
						break
					}
					dst[c], dst[parent] = dst[parent], dst[c]
					c = parent
				}
			case compareScored(hit, dst[0]) < 0:
				dst[0] = hit
				for c := 0; ; {
					worst := c
					for _, k := range [2]int{2*c + 1, 2*c + 2} {
						if k < len(dst) && compareScored(dst[k], dst[worst]) > 0 {
							worst = k
						}
					}
					if worst == c {
						break
					}
					dst[c], dst[worst] = dst[worst], dst[c]
					c = worst
				}
			}
		}
		scratchPool.Put(s)
		return dst
	}

	var hits []scored
	workers := min(runtime.GOMAXPROCS(0), 8)
	if n < parallelThreshold || workers < 2 {
		hits = scoreRange(0, n)
	} else {
		parts := make([][]scored, workers)
		var wg sync.WaitGroup
		chunk := (n + workers - 1) / workers
		for w := range workers {
			lo, hi := w*chunk, min((w+1)*chunk, n)
			if lo >= hi {
				break
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				parts[w] = scoreRange(lo, hi)
			}()
		}
		wg.Wait()
		for _, part := range parts {
			hits = append(hits, part...)
		}
	}

	slices.SortFunc(hits, compareScored)
	if limit > 0 && limit < len(hits) {
		hits = hits[:limit]
	}
	out := make([]Result, len(hits))
	for i, hit := range hits {
		t := text(int(hit.idx))
		_, pos, _ := p.Match(t)
		out[i] = Result{Index: int(hit.idx), Text: t, Score: int(hit.score), Positions: pos}
	}
	return out
}

func compareScored(a, b scored) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.size, b.size), cmp.Compare(a.idx, b.idx))
}
