package product

import (
	"local/polar-mic/internal/measure"
	"math"
)

func sample() measure.Input {
	input := measure.Input{FFT: 512, Frequencies: []float64{500, 1000, 2000}, MinimumCoherence: 0.85, MaxGap: 55}
	for angle := 0; angle < 360; angle += 45 {
		mic, ref := make([]float64, 1536), make([]float64, 1536)
		shape := 0.56 + 0.44*math.Cos(float64(angle)*math.Pi/180)
		for i := range mic {
			t := 2 * math.Pi * float64(i) / 16000
			ref[i] = 0.22*math.Sin(500*t) + 0.19*math.Sin(1000*t) + 0.18*math.Sin(2000*t)
			mic[i] = 0.22*shape*math.Sin(500*t) + 0.19*math.Pow(shape, 1.5)*math.Sin(1000*t) + 0.18*shape*shape*math.Sin(2000*t)
		}
		input.Captures = append(input.Captures, measure.Capture{Angle: float64(angle), WAV: measure.EncodeWAV(16000, mic, ref)})
	}
	return input
}
