package measure

import "math"

func aggregate(s tally, windows, size int, minimum float64) Reading {
	normal := float64(windows) * float64(size*size)
	if s.in/normal < 1e-10 {
		return Reading{Status: "reference_silent"}
	}
	if s.out/normal < 1e-12 {
		return Reading{Status: "output_silent"}
	}
	coherence := min(1, square(s.cross)/(s.in*s.out))
	refPhase := math.Atan2(imag(s.reference), real(s.reference)) * 180 / math.Pi
	if coherence < minimum || square(s.cross) == 0 {
		return Reading{Status: "incoherent", Coherence: coherence, RefPhase: &refPhase}
	}
	h := s.cross / complex(s.in, 0)
	gain := 10 * math.Log10(square(h))
	phase := math.Atan2(imag(h), real(h)) * 180 / math.Pi
	return Reading{Status: "measured", GainDB: &gain, Phase: &phase, RefPhase: &refPhase, Coherence: coherence}
}
