package measure

// Segment 标记一段未计入估计的时间，reason 取
// paused（停发）、ambiguous（身份多解）、deviation（偏离目标容差）或 interference（无法归属的检测）。
type Segment struct {
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Reason string  `json:"reason"`
}
type Reading struct {
	Angle      float64   `json:"angle"`
	Status     string    `json:"status"`
	GainDB     *float64  `json:"gain_db"`
	RelativeDB *float64  `json:"relative_db"`
	Phase      *float64  `json:"phase"`
	Coherence  float64   `json:"coherence"`
	Windows    int       `json:"windows"`
	Clips      int       `json:"clips"`
	Review     []Segment `json:"review,omitempty"`
}
type Width struct {
	Left  *float64 `json:"left"`
	Right *float64 `json:"right"`
	Total *float64 `json:"total"`
}
type Band struct {
	Name      string    `json:"name,omitempty"`
	Requested float64   `json:"requested"`
	Actual    float64   `json:"actual"`
	AxisDB    *float64  `json:"axis_db"`
	FrontBack *float64  `json:"front_back"`
	Width     Width     `json:"width"`
	Points    []Reading `json:"points"`
}
type Report struct {
	Rate   int     `json:"rate"`
	Bands  []Band  `json:"bands"`
	MaxGap float64 `json:"max_gap"`
}
