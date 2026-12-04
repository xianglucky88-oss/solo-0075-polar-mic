package measure

type Reading struct {
	Angle      float64  `json:"angle"`
	Status     string   `json:"status"`
	GainDB     *float64 `json:"gain_db"`
	RelativeDB *float64 `json:"relative_db"`
	Phase      *float64 `json:"phase"`
	RefPhase   *float64 `json:"ref_phase"`
	Coherence  float64  `json:"coherence"`
	Windows    int      `json:"windows"`
	Clips      int      `json:"clips"`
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
	Rate   int           `json:"rate"`
	Bands  []Band        `json:"bands"`
	MaxGap float64       `json:"max_gap"`
	Timing *TimingReport `json:"timing,omitempty"`
}

// TimingReport 是参考通道授时验收结果。各站时间差均相对 0° 首站，
// 单位为秒；正值表示该站参考信号相对首站延迟（相位滞后）。
type TimingReport struct {
	Verdict   string           `json:"verdict"`
	Stations  []TimingStation  `json:"stations"`
	Closing   *TimingClosing   `json:"closing,omitempty"`
	Conflicts []TimingConflict `json:"conflicts"`
	Gaps      []TimingGap      `json:"gaps"`
}

// TimingStation 是单个方位站的授时解。
type TimingStation struct {
	Angle        float64   `json:"angle"`
	Status       string    `json:"status"`
	DelaySec     *float64  `json:"delay_sec"`
	SpreadSec    float64   `json:"spread_sec"`
	Frequencies  []float64 `json:"frequencies"`
	MissingFreqs []float64 `json:"missing_frequencies,omitempty"`
	Alternatives []float64 `json:"alternatives,omitempty"`
}

// TimingClosing 是回到 0° 的收尾录音与开头录音的同位核对。
type TimingClosing struct {
	Status       string    `json:"status"`
	OpeningDelay *float64  `json:"opening_delay_sec,omitempty"`
	ClosingDelay *float64  `json:"closing_delay_sec,omitempty"`
	Difference   *float64  `json:"difference_sec,omitempty"`
	Frequencies  []float64 `json:"frequencies"`
}

// TimingConflict 描述无法贯通整圈的冲突及其位置。
// Kind 取值：start_marker（起始标记）、adjacent（相邻站）、zero_endpoint（零度首末同位）。
type TimingConflict struct {
	Kind        string    `json:"kind"`
	Stations    []float64 `json:"stations"`
	Frequencies []float64 `json:"frequencies"`
	Detail      string    `json:"detail"`
}

// TimingGap 描述超出最大跨角或缺相位证据而未覆盖的角段。
type TimingGap struct {
	FromAngle float64 `json:"from_angle"`
	ToAngle   float64 `json:"to_angle"`
	Span      float64 `json:"span"`
	Reason    string  `json:"reason"`
}
