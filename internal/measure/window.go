package measure

import "math"

func hann(n int) []float64 {
	weights := make([]float64, n)
	for i := range weights {
		weights[i] = .5 - .5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	return weights
}
func window(samples []float64, weights []float64, dest []complex128) {
	mean := 0.0
	for _, s := range samples {
		mean += s
	}
	mean /= float64(len(samples))
	for i, s := range samples {
		dest[i] = complex((s-mean)*weights[i], 0)
	}
}
