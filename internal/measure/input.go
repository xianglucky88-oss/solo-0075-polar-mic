package measure

type Capture struct {
	Angle float64 `json:"angle"`
	WAV   []byte  `json:"wav"`
}

// Block 以样本序号表示录音内等长、互不重叠的区间 [Start, Start+Length)。
type Block struct {
	Start  int `json:"start"`
	Length int `json:"length"`
}

// NullOrder 是单个请求频点的窄陷验收工单。
type NullOrder struct {
	Frequency        float64 `json:"frequency"`
	MinimumAmplitude float64 `json:"minimum_amplitude"`
	RequiredDecayDB  float64 `json:"required_decay_db"`
	Confidence       float64 `json:"confidence"`
	SilenceBlocks    []Block `json:"silence_blocks"`
	ExcitationBlocks []Block `json:"excitation_blocks"`
}

// Acceptance 承载窄陷验收工单；缺省时只执行原指向测量流程。
type Acceptance struct {
	SilenceBlocks    []Block     `json:"silence_blocks"`
	ExcitationBlocks []Block     `json:"excitation_blocks"`
	Orders           []NullOrder `json:"orders"`
}

type Input struct {
	Captures         []Capture   `json:"captures"`
	FFT              int         `json:"fft"`
	Frequencies      []float64   `json:"frequencies"`
	MinimumCoherence float64     `json:"minimum_coherence"`
	MaxGap           float64     `json:"max_gap"`
	Acceptance       *Acceptance `json:"acceptance,omitempty"`
}
type Recording struct {
	Rate  int
	Mic   []float64
	Ref   []float64
	Clips int
}
