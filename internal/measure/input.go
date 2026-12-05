package measure

type Trigger struct {
	MicMS float64 `json:"mic_ms"`
	RefMS float64 `json:"ref_ms"`
}

type Capture struct {
	Angle   float64  `json:"angle"`
	WAV     []byte   `json:"wav"`
	Take    string   `json:"take,omitempty"`
	Trigger *Trigger `json:"trigger,omitempty"`
}

type Input struct {
	Captures           []Capture `json:"captures"`
	FFT                int       `json:"fft"`
	Frequencies        []float64 `json:"frequencies"`
	MinimumCoherence   float64   `json:"minimum_coherence"`
	MaxGap             float64   `json:"max_gap"`
	TimingTolerance    float64   `json:"timing_tolerance_ms"`
	PhaseTolerance     float64   `json:"phase_tolerance_deg"`
	AmplitudeTolerance float64   `json:"amplitude_tolerance_db"`
}

type Recording struct {
	Rate    int
	Mic     []float64
	Ref     []float64
	Clips   int
	ClipMic []bool
	ClipRef []bool
}

func (r Recording) clipped(i int) bool {
	return (i < len(r.ClipMic) && r.ClipMic[i]) || (i < len(r.ClipRef) && r.ClipRef[i])
}

const (
	defaultTimingTolerance    = 0.5
	defaultPhaseTolerance     = 10
	defaultAmplitudeTolerance = 0.5
)

// withDefaults supplies the work-order tolerances when a project omits them.
func withDefaults(input Input) Input {
	if input.TimingTolerance == 0 {
		input.TimingTolerance = defaultTimingTolerance
	}
	if input.PhaseTolerance == 0 {
		input.PhaseTolerance = defaultPhaseTolerance
	}
	if input.AmplitudeTolerance == 0 {
		input.AmplitudeTolerance = defaultAmplitudeTolerance
	}
	return input
}
