package measure

type Reading struct {
	Angle      float64  `json:"angle"`
	Status     string   `json:"status"`
	GainDB     *float64 `json:"gain_db"`
	RelativeDB *float64 `json:"relative_db"`
	Phase      *float64 `json:"phase"`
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
	Null      *NullBand `json:"null,omitempty"`
}

// Interval 是某量的双侧置信区间，单位与该量一致。
type Interval struct {
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

// NullPoint 是单站单频点的窄陷验收证据。
// 参考或拾音无法与底噪区分时，对应区间只给上界（Lower=0，Upper 为置信上界），
// 且不报告相位；未激发或待查台位不产生测得点。
type NullPoint struct {
	Angle             float64   `json:"angle"`
	Status            string    `json:"status"`
	Reference         *Interval `json:"reference"`
	Pickup            *Interval `json:"pickup"`
	Transfer          *Interval `json:"transfer,omitempty"`
	RelativeDB        *Interval `json:"relative_db,omitempty"`
	Phase             *float64  `json:"phase,omitempty"`
	Coherence         float64   `json:"coherence"`
	NoiseMic          float64   `json:"noise_mic"`
	NoiseRef          float64   `json:"noise_ref"`
	SilenceWindows    int       `json:"silence_windows"`
	ExcitationWindows int       `json:"excitation_windows"`
	Reasons           []string  `json:"reasons,omitempty"`
}

// AngleInterval 用相邻有证据台位的幅度区间约束的交角范围。
type AngleInterval struct {
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

// NullBand 是一个请求频点整圈的联合验收结论。
type NullBand struct {
	Requested        float64        `json:"requested"`
	Actual           float64        `json:"actual"`
	MinimumAmplitude float64        `json:"minimum_amplitude"`
	RequiredDecayDB  float64        `json:"required_decay_db"`
	Confidence       float64        `json:"confidence"`
	AxisPass         bool           `json:"axis_pass"`
	Points           []NullPoint    `json:"points"`
	Decay            []NullDecay    `json:"decay,omitempty"`
	HalfPowerLeft    *AngleInterval `json:"half_power_left,omitempty"`
	HalfPowerRight   *AngleInterval `json:"half_power_right,omitempty"`
}

type Report struct {
	Rate   int     `json:"rate"`
	Bands  []Band  `json:"bands"`
	MaxGap float64 `json:"max_gap"`
}
