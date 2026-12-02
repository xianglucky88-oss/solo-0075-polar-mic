package measure

type Capture struct {
	Angle float64 `json:"angle"`
	WAV   []byte  `json:"wav"`
}
type Input struct {
	Captures         []Capture `json:"captures"`
	FFT              int       `json:"fft"`
	Frequencies      []float64 `json:"frequencies"`
	MinimumCoherence float64   `json:"minimum_coherence"`
	MaxGap           float64   `json:"max_gap"`
}
type Recording struct {
	Rate  int
	Mic   []float64
	Ref   []float64
	Clips int
}
