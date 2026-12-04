package measure

import (
	"fmt"
	"math"
	"math/cmplx"
)

type tally struct {
	cross     complex128
	reference complex128
	in, out   float64
}

func square(c complex128) float64 { return real(c)*real(c) + imag(c)*imag(c) }
func analyze(r Recording, size int, hz []float64) ([]tally, []float64, int, error) {
	step := size / 2
	if len(r.Ref) < size+2*step {
		return nil, nil, 0, fmt.Errorf("录音不足三个分析窗")
	}
	bins := make([]int, len(hz))
	actual := make([]float64, len(hz))
	for i, freq := range hz {
		bin := int(math.Round(freq * float64(size) / float64(r.Rate)))
		if bin < 1 || bin >= size/2 || (i > 0 && bin <= bins[i-1]) {
			return nil, nil, 0, fmt.Errorf("频点过近或超出有效频带：%g Hz", freq)
		}
		bins[i] = bin
		actual[i] = float64(bin*r.Rate) / float64(size)
	}
	sums := make([]tally, len(bins))
	a, b := make([]complex128, size), make([]complex128, size)
	weights := hann(size)
	count := 0
	for start := 0; start+size <= len(r.Ref); start += step {
		end := start + size
		count++
		window(r.Mic[start:end], weights, a)
		window(r.Ref[start:end], weights, b)
		fft(a)
		fft(b)
		for i, bin := range bins {
			sums[i].cross += a[bin] * cmplx.Conj(b[bin])
			sums[i].reference += b[bin]
			sums[i].in += square(b[bin])
			sums[i].out += square(a[bin])
		}
	}
	return sums, actual, count, nil
}
