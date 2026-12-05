package measure

import (
	"fmt"
	"math"
	"testing"
)

type rng3 struct{ s uint64 }

func (r *rng3) unit() float64 {
	r.s = r.s*2862933555777941757 + 3037000493
	return float64(r.s>>11) / float64(uint64(1)<<53)
}
func (r *rng3) gauss() float64 {
	u1, u2 := math.Max(r.unit(), 1e-12), r.unit()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

// 端到端蒙特卡洛覆盖率检验：静音块估噪 + 激发块幅度区间，
// 95% 双侧区间应在约 95% 的试验中覆盖真实幅度。
func TestAmplitudeCoverage(t *testing.T) {
	size := 512
	bin := 16
	rate := 16000
	weights := hann(size)
	trials := 2000
	sigma := 0.004
	confidence := 0.95
	silenceBlocks := []Block{{Start: 0, Length: 512}, {Start: 512, Length: 512}}
	excitationBlocks := []Block{{Start: 1024, Length: 512}, {Start: 1536, Length: 512}}
	total := 2048
	omega := 2 * math.Pi * 500 / float64(rate)

	for _, amp := range []float64{0.0, 0.008, 0.22} {
		covered, resolved := 0, 0
		var lowerSum, upperSum float64
		for tr := 0; tr < trials; tr++ {
			rec := Recording{Rate: rate, Mic: make([]float64, total), Ref: make([]float64, total)}
			r := rng3{s: uint64(tr*97 + int(amp*10000))}
			for i := range rec.Ref {
				rec.Ref[i] = sigma * r.gauss()
				rec.Mic[i] = sigma * r.gauss()
				if i >= 1024 && amp > 0 {
					rec.Mic[i] += amp * math.Sin(omega*float64(i))
					rec.Ref[i] += amp * math.Sin(omega*float64(i))
				}
			}
			var silent, active blockStats
			for _, b := range silenceBlocks {
				s := collectBlock(rec, b, size, bin, weights)
				silent.windows += s.windows
				silent.in += s.in
				silent.out += s.out
			}
			for _, b := range excitationBlocks {
				s := collectBlock(rec, b, size, bin, weights)
				active.windows += s.windows
				active.in += s.in
				active.out += s.out
			}
			ev := estimateChannel(active.in, blockStats{windows: silent.windows, in: silent.in}, active.windows, size, confidence)
			if ev.resolved {
				resolved++
			}
			if amp >= ev.amplitude.Lower && amp <= ev.amplitude.Upper {
				covered++
			}
			lowerSum += ev.amplitude.Lower
			upperSum += ev.amplitude.Upper
		}
		fmt.Printf("amp=%.3f coverage=%.4f resolvedRate=%.4f mean[low,up]=[%.5f,%.5f]\n",
			amp, float64(covered)/float64(trials), float64(resolved)/float64(trials),
			lowerSum/float64(trials), upperSum/float64(trials))
	}
}
