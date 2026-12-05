package measure

import (
	"fmt"
	"math"
	"math/cmplx"
)

// statistics accumulates the complex products of the usable windows of one
// take for a single analysis bin. Windows that contain a full-scale sample in
// either channel never contribute; the surviving windows of the same take stay
// in play and still face the coherence gate.
type statistics struct {
	cross   complex128
	in, out float64
	windows int
}

type droppedWindow struct {
	start   int
	samples int
	reason  string
}

func square(c complex128) float64 { return real(c)*real(c) + imag(c)*imag(c) }

// phaseOf reports the angle of a complex response in degrees.
func phaseOf(c complex128) float64 {
	return math.Atan2(imag(c), real(c)) * 180 / math.Pi
}

// rebase rotates a measured phase onto the common reference timing. When the
// reference channel carries an extra delay d, its phase is late by 2*pi*f*d, so
// the cross phase must lose that much. Gain and coherence are untouched because
// the same take supplies both channels.
func rebase(phase, hertz, delayMS float64) float64 {
	if delayMS == 0 {
		return phase
	}
	return normalizePhase(phase - 360*hertz*delayMS/1000)
}

func normalizePhase(degrees float64) float64 {
	degrees = math.Mod(degrees+180, 360)
	if degrees < 0 {
		degrees += 360
	}
	return degrees - 180
}

// analyze returns one statistics record per bin. A window in which either
// channel touches digital full scale is excluded from that window's estimate,
// while the remaining unpolluted windows of the same take keep contributing.
func analyze(r Recording, size int, hz []float64) ([]statistics, []float64, []droppedWindow, error) {
	step := size / 2
	if len(r.Ref) < size+2*step {
		return nil, nil, nil, fmt.Errorf("录音不足三个分析窗")
	}
	bins := make([]int, len(hz))
	actual := make([]float64, len(hz))
	for i, freq := range hz {
		bin := int(math.Round(freq * float64(size) / float64(r.Rate)))
		if bin < 1 || bin >= size/2 || (i > 0 && bin <= bins[i-1]) {
			return nil, nil, nil, fmt.Errorf("频点过近或超出有效频带：%g Hz", freq)
		}
		bins[i] = bin
		actual[i] = float64(bin*r.Rate) / float64(size)
	}
	stats := make([]statistics, len(bins))
	a, b := make([]complex128, size), make([]complex128, size)
	weights := hann(size)
	var dropped []droppedWindow
	for start := 0; start+size <= len(r.Ref); start += step {
		if reason := clipReason(r, start, start+size); reason != "" {
			dropped = append(dropped, droppedWindow{start: start, samples: size, reason: reason})
			continue
		}
		window(r.Mic[start:start+size], weights, a)
		window(r.Ref[start:start+size], weights, b)
		fft(a)
		fft(b)
		for i, bin := range bins {
			stats[i].cross += a[bin] * cmplx.Conj(b[bin])
			stats[i].in += square(b[bin])
			stats[i].out += square(a[bin])
			stats[i].windows++
		}
	}
	return stats, actual, dropped, nil
}

func clipReason(r Recording, start, end int) string {
	mic, ref := false, false
	for i := start; i < end && i < len(r.Mic); i++ {
		if i < len(r.ClipMic) && r.ClipMic[i] {
			mic = true
		}
		if i < len(r.ClipRef) && r.ClipRef[i] {
			ref = true
		}
	}
	switch {
	case mic && ref:
		return "clip_both"
	case mic:
		return "clip_mic"
	case ref:
		return "clip_ref"
	}
	return ""
}
