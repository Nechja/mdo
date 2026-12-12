package voice

import (
	"math"
	"slices"
	"time"
)

const (
	edgePadding     = 15
	noiseFloorRank  = 0.2
	noiseMultiplier = 2.5
	peakFraction    = 0.5
	minThreshold    = 0.005
	minSpeech       = 250 * time.Millisecond
)

func TrimSilence(samples []float32, sampleRate int) []float32 {
	if sampleRate <= 0 {
		sampleRate = SampleRate
	}
	frameSize := max(sampleRate/50, 1)
	levels := frameLevels(samples, frameSize)
	if len(levels) == 0 {
		return nil
	}
	threshold := speechThreshold(levels)
	first := slices.IndexFunc(levels, func(l float64) bool { return l >= threshold })
	if first < 0 {
		return nil
	}
	last := len(levels) - 1
	for last > first && levels[last] < threshold {
		last--
	}
	start := max(first-edgePadding, 0) * frameSize
	end := min((last+1+edgePadding)*frameSize, len(samples))
	trimmed := samples[start:end]
	if Duration(trimmed, sampleRate) < minSpeech {
		return nil
	}
	return trimmed
}

func frameLevels(samples []float32, frameSize int) []float64 {
	levels := make([]float64, 0, len(samples)/frameSize)
	for start := 0; start+frameSize <= len(samples); start += frameSize {
		var sum float64
		for _, s := range samples[start : start+frameSize] {
			sum += float64(s) * float64(s)
		}
		levels = append(levels, math.Sqrt(sum/float64(frameSize)))
	}
	return levels
}

func speechThreshold(levels []float64) float64 {
	sorted := slices.Sorted(slices.Values(levels))
	floor := sorted[int(float64(len(sorted)-1)*noiseFloorRank)]
	peak := sorted[len(sorted)-1]
	return max(min(floor*noiseMultiplier, peak*peakFraction), minThreshold)
}
