package measure

type Capture struct {
	Angle float64 `json:"angle"`
	WAV   []byte  `json:"wav"`
}
type Input struct {
	Captures         []Capture      `json:"captures"`
	FFT              int            `json:"fft"`
	Frequencies      []float64      `json:"frequencies"`
	MinimumCoherence float64        `json:"minimum_coherence"`
	MaxGap           float64        `json:"max_gap"`
	WorkOrder        *WorkOrder     `json:"work_order,omitempty"`
	Sweeps           []SweepSheet   `json:"sweeps,omitempty"`
	DisabledSweeps   []string       `json:"disabled_sweeps,omitempty"`
	DisableLog       []DisableEvent `json:"disable_log,omitempty"`
}

// WorkOrder is the acceptance ticket: the factor gate, the reporting precision
// and the per-degree slew limit that the reconstructed power curve must obey.
type WorkOrder struct {
	Threshold          float64   `json:"threshold"`
	FactorDecimals     int       `json:"factor_decimals"`
	MaxChangePerDegree float64   `json:"max_change_per_degree"`
	PlannedStations    []float64 `json:"planned_stations,omitempty"`
}

// SweepSheet is one constant-speed sweep record over a circular angular arc.
// CumulativeMin/Max are the proven range of the integrated linear transfer
// power over the arc, in linear-power·degrees on the fixed-point power scale.
type SweepSheet struct {
	ID            string  `json:"id"`
	Frequency     float64 `json:"frequency"`
	StartAngle    float64 `json:"start_angle"`
	EndAngle      float64 `json:"end_angle"`
	Direction     string  `json:"direction"`
	CumulativeMin float64 `json:"cumulative_min"`
	CumulativeMax float64 `json:"cumulative_max"`
	Note          string  `json:"note,omitempty"`
}

// DisableEvent records a reviewer's enable/disable action on a sweep sheet so
// the downloaded report keeps the audit trail needed to recompute the verdict.
type DisableEvent struct {
	SheetID string `json:"sheet_id"`
	Action  string `json:"action"`
	Seq     int    `json:"seq,omitempty"`
}
type Recording struct {
	Rate  int
	Mic   []float64
	Ref   []float64
	Clips int
}
