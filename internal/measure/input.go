package measure

type Capture struct {
	Angle float64 `json:"angle"`
	WAV   []byte  `json:"wav"`
}
type TimingSpec struct {
	PhaseToleranceDeg float64  `json:"phase_tolerance_deg"`
	DelayToleranceSec float64  `json:"delay_tolerance_sec"`
	MaxGapDeg         float64  `json:"max_gap_deg"`
	MarkerWindowSec   float64  `json:"marker_window_sec"`
	Closing           *Capture `json:"closing"`
}
type Input struct {
	Captures         []Capture   `json:"captures"`
	FFT              int         `json:"fft"`
	Frequencies      []float64   `json:"frequencies"`
	MinimumCoherence float64     `json:"minimum_coherence"`
	MaxGap           float64     `json:"max_gap"`
	Timing           *TimingSpec `json:"timing"`
}
type Recording struct {
	Rate  int
	Mic   []float64
	Ref   []float64
	Clips int
}
