package measure

type DroppedWindow struct {
	Start   int     `json:"start"`
	Samples int     `json:"samples"`
	StartMS float64 `json:"start_ms"`
	Reason  string  `json:"reason"`
}

// Take is the raw estimate of one recording, retained so a take can be reopened
// together with the windows that were rejected. RawPhase is the phase exactly as
// measured; Phase is the same reading rebased onto the common reference timing.
type Take struct {
	Index     int             `json:"index"`
	Name      string          `json:"name"`
	Status    string          `json:"status"`
	GainDB    *float64        `json:"gain_db"`
	RawPhase  *float64        `json:"raw_phase"`
	Phase     *float64        `json:"phase"`
	Coherence float64         `json:"coherence"`
	Windows   int             `json:"windows"`
	Clips     int             `json:"clips"`
	DelayMS   float64         `json:"delay_ms"`
	Accepted  bool            `json:"accepted"`
	Dropped   []DroppedWindow `json:"dropped_windows,omitempty"`
}

type Reading struct {
	Angle      float64  `json:"angle"`
	Status     string   `json:"status"`
	GainDB     *float64 `json:"gain_db"`
	RelativeDB *float64 `json:"relative_db"`
	Phase      *float64 `json:"phase"`
	Coherence  float64  `json:"coherence"`
	Windows    int      `json:"windows"`
	Clips      int      `json:"clips"`
	Takes      []Take   `json:"takes,omitempty"`
}
type Width struct {
	Left  *float64 `json:"left"`
	Right *float64 `json:"right"`
	Total *float64 `json:"total"`
}
type Band struct {
	Requested float64   `json:"requested"`
	Actual    float64   `json:"actual"`
	AxisDB    *float64  `json:"axis_db"`
	FrontBack *float64  `json:"front_back"`
	Width     Width     `json:"width"`
	Points    []Reading `json:"points"`
}
type Report struct {
	Rate                 int     `json:"rate"`
	Bands                []Band  `json:"bands"`
	MaxGap               float64 `json:"max_gap"`
	TimingToleranceMS    float64 `json:"timing_tolerance_ms"`
	PhaseToleranceDeg    float64 `json:"phase_tolerance_deg"`
	AmplitudeToleranceDB float64 `json:"amplitude_tolerance_db"`
}
