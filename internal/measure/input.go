package measure

type Capture struct {
	Angle float64 `json:"angle"`
	WAV   []byte  `json:"wav"`
}

// Excitation 描述工单中一路窄带激励：起始频率区间、单位时间最大漂移、
// 目标频率及其容差。漂移与容差单位分别为 Hz/s 与 Hz。
type Excitation struct {
	Name      string  `json:"name"`
	StartMin  float64 `json:"start_min"`
	StartMax  float64 `json:"start_max"`
	MaxDrift  float64 `json:"max_drift"`
	Target    float64 `json:"target"`
	Tolerance float64 `json:"tolerance"`
}
type Input struct {
	Captures         []Capture    `json:"captures"`
	FFT              int          `json:"fft"`
	Frequencies      []float64    `json:"frequencies"`
	MinimumCoherence float64      `json:"minimum_coherence"`
	MaxGap           float64      `json:"max_gap"`
	Excitations      []Excitation `json:"excitations,omitempty"`
}
type Recording struct {
	Rate  int
	Mic   []float64
	Ref   []float64
	Clips int
}
